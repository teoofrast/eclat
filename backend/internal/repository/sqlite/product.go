package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"eclat/internal/domain"
	"eclat/internal/usecase"
)

const productColumns = `p.id, p.public_id, p.name, p.description, p.price_minor, p.sale_price_minor, p.stock, p.image_url, p.active, p.category_id, p.label, p.label_color, p.deleted_at, p.created_at, p.updated_at`

var errNoCategory = domain.Invalid("Такой категории нет")

type ProductRepo struct{ db *DB }

func NewProductRepo(db *DB) *ProductRepo { return &ProductRepo{db: db} }

// productDest возвращает приёмники Scan для productColumns и функцию,
// которую нужно вызвать после Scan, чтобы заполнить даты.
func productDest(p *domain.Product) (dest []any, finish func()) {
	var created, updated int64
	var deleted sql.NullInt64
	dest = []any{&p.ID, &p.PublicID, &p.Name, &p.Description, &p.PriceMinor, &p.SalePriceMinor, &p.Stock, &p.ImageURL, &p.Active, &p.CategoryID, &p.Label, &p.LabelColor, &deleted, &created, &updated}
	return dest, func() {
		if deleted.Valid {
			t := time.Unix(deleted.Int64, 0)
			p.DeletedAt = &t
		}
		p.CreatedAt = time.Unix(created, 0)
		p.UpdatedAt = time.Unix(updated, 0)
	}
}

func (r *ProductRepo) Create(ctx context.Context, p *domain.Product) error {
	res, err := r.db.q(ctx).ExecContext(ctx,
		`INSERT INTO products (public_id, name, name_search, description, price_minor, sale_price_minor, stock, image_url, active, category_id, label, label_color, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.PublicID, p.Name, strings.ToLower(p.Name), p.Description, p.PriceMinor, p.SalePriceMinor, p.Stock, p.ImageURL, p.Active,
		p.CategoryID, p.Label, p.LabelColor, p.CreatedAt.Unix(), p.UpdatedAt.Unix())
	if isForeignKeyViolation(err) {
		return errNoCategory
	}
	if err != nil {
		return err
	}
	p.ID, err = res.LastInsertId()
	return err
}

// Update не трогает фото: главным фото управляют AddImage, RemoveImage и SetMainImage.
func (r *ProductRepo) Update(ctx context.Context, p *domain.Product) error {
	res, err := r.db.q(ctx).ExecContext(ctx,
		`UPDATE products
		 SET name = ?, name_search = ?, description = ?, price_minor = ?, sale_price_minor = ?, stock = ?, active = ?, category_id = ?, label = ?, label_color = ?, updated_at = ?
		 WHERE id = ?`,
		p.Name, strings.ToLower(p.Name), p.Description, p.PriceMinor, p.SalePriceMinor, p.Stock, p.Active,
		p.CategoryID, p.Label, p.LabelColor, p.UpdatedAt.Unix(), p.ID)
	if isForeignKeyViolation(err) {
		return errNoCategory
	}
	return mustAffect(res, err, domain.ErrNotFound)
}

func (r *ProductRepo) SetDeleted(ctx context.Context, id int64, at *time.Time) error {
	var deleted sql.NullInt64
	if at != nil {
		deleted = sql.NullInt64{Int64: at.Unix(), Valid: true}
	}
	res, err := r.db.q(ctx).ExecContext(ctx, `UPDATE products SET deleted_at = ? WHERE id = ?`, deleted, id)
	return mustAffect(res, err, domain.ErrNotFound)
}

func (r *ProductRepo) Delete(ctx context.Context, id int64) error {
	res, err := r.db.q(ctx).ExecContext(ctx, `DELETE FROM products WHERE id = ?`, id)
	return mustAffect(res, err, domain.ErrNotFound)
}

func (r *ProductRepo) GetByID(ctx context.Context, id int64) (*domain.Product, error) {
	var p domain.Product
	dest, finish := productDest(&p)
	err := r.db.q(ctx).QueryRowContext(ctx, `SELECT `+productColumns+` FROM products p WHERE p.id = ?`, id).Scan(dest...)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	finish()
	if p.Images, err = r.images(ctx, id); err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *ProductRepo) images(ctx context.Context, productID int64) ([]domain.ProductImage, error) {
	rows, err := r.db.q(ctx).QueryContext(ctx,
		`SELECT id, url FROM product_images WHERE product_id = ? ORDER BY position, id`, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	images := []domain.ProductImage{}
	for rows.Next() {
		var img domain.ProductImage
		if err := rows.Scan(&img.ID, &img.URL); err != nil {
			return nil, err
		}
		images = append(images, img)
	}
	return images, rows.Err()
}

func (r *ProductRepo) AddImage(ctx context.Context, productID int64, url string) error {
	return r.db.WithinTx(ctx, func(ctx context.Context) error {
		if _, err := r.db.q(ctx).ExecContext(ctx,
			`INSERT INTO product_images (product_id, url, position)
			 SELECT ?, ?, COALESCE(MAX(position), 0) + 1 FROM product_images WHERE product_id = ?`,
			productID, url, productID); err != nil {
			return err
		}
		return r.syncMainImage(ctx, productID)
	})
}

func (r *ProductRepo) RemoveImage(ctx context.Context, productID, imageID int64) (string, error) {
	var url string
	err := r.db.WithinTx(ctx, func(ctx context.Context) error {
		err := r.db.q(ctx).QueryRowContext(ctx,
			`DELETE FROM product_images WHERE id = ? AND product_id = ? RETURNING url`, imageID, productID).Scan(&url)
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ErrNotFound
		}
		if err != nil {
			return err
		}
		return r.syncMainImage(ctx, productID)
	})
	return url, err
}

func (r *ProductRepo) SetMainImage(ctx context.Context, productID, imageID int64) error {
	return r.db.WithinTx(ctx, func(ctx context.Context) error {
		res, err := r.db.q(ctx).ExecContext(ctx,
			`UPDATE product_images
			 SET position = (SELECT MIN(position) FROM product_images WHERE product_id = ?) - 1
			 WHERE id = ? AND product_id = ?`, productID, imageID, productID)
		if err := mustAffect(res, err, domain.ErrNotFound); err != nil {
			return err
		}
		return r.syncMainImage(ctx, productID)
	})
}

// syncMainImage записывает в products.image_url адрес первого фото товара (или пусто).
func (r *ProductRepo) syncMainImage(ctx context.Context, productID int64) error {
	res, err := r.db.q(ctx).ExecContext(ctx,
		`UPDATE products
		 SET image_url = COALESCE((SELECT url FROM product_images WHERE product_id = ? ORDER BY position, id LIMIT 1), '')
		 WHERE id = ?`, productID, productID)
	return mustAffect(res, err, domain.ErrNotFound)
}

func (r *ProductRepo) IDByPublicID(ctx context.Context, publicID string) (int64, error) {
	var id int64
	err := r.db.q(ctx).QueryRowContext(ctx, `SELECT id FROM products WHERE public_id = ?`, publicID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, domain.ErrNotFound
	}
	return id, err
}

func (r *ProductRepo) List(ctx context.Context, f usecase.ProductFilter) ([]domain.Product, int, error) {
	where := []string{"1 = 1"}
	var args []any
	if f.OnlyActive {
		where = append(where, "p.active = 1 AND p.deleted_at IS NULL")
	}
	if q := strings.ToLower(strings.TrimSpace(f.Query)); q != "" {
		where = append(where, "instr(p.name_search, ?) > 0")
		args = append(args, q)
	}
	if f.CategoryID != 0 {
		where = append(where, "p.category_id = ?")
		args = append(args, f.CategoryID)
	}
	cond := strings.Join(where, " AND ")

	var total int
	if err := r.db.q(ctx).QueryRowContext(ctx, `SELECT COUNT(*) FROM products p WHERE `+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := r.db.q(ctx).QueryContext(ctx,
		`SELECT `+productColumns+` FROM products p WHERE `+cond+` ORDER BY p.stock = 0, p.id DESC LIMIT ? OFFSET ?`,
		append(args, f.Limit, f.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := []domain.Product{}
	for rows.Next() {
		var p domain.Product
		dest, finish := productDest(&p)
		if err := rows.Scan(dest...); err != nil {
			return nil, 0, err
		}
		finish()
		items = append(items, p)
	}
	return items, total, rows.Err()
}

func (r *ProductRepo) DecreaseStock(ctx context.Context, id int64, qty int) error {
	res, err := r.db.q(ctx).ExecContext(ctx,
		`UPDATE products SET stock = stock - ? WHERE id = ? AND stock >= ?`, qty, id, qty)
	return mustAffect(res, err, domain.ErrInsufficientStock)
}

func (r *ProductRepo) IncreaseStock(ctx context.Context, id int64, qty int) error {
	_, err := r.db.q(ctx).ExecContext(ctx, `UPDATE products SET stock = stock + ? WHERE id = ?`, qty, id)
	return err
}

// mustAffect возвращает ifNone, если запрос не затронул ни одной строки.
func mustAffect(res sql.Result, err, ifNone error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ifNone
	}
	return nil
}
