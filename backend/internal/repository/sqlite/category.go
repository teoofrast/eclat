package sqlite

import (
	"context"

	"eclat/internal/domain"
)

type CategoryRepo struct{ db *DB }

func NewCategoryRepo(db *DB) *CategoryRepo { return &CategoryRepo{db: db} }

func (r *CategoryRepo) List(ctx context.Context) ([]domain.Category, error) {
	// Сравнение побайтовое, но для кириллицы в UTF-8 оно совпадает с алфавитом (кроме «ё»).
	rows, err := r.db.q(ctx).QueryContext(ctx, `SELECT id, name FROM categories ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	categories := []domain.Category{}
	for rows.Next() {
		var c domain.Category
		if err := rows.Scan(&c.ID, &c.Name); err != nil {
			return nil, err
		}
		categories = append(categories, c)
	}
	return categories, rows.Err()
}

func (r *CategoryRepo) Create(ctx context.Context, c *domain.Category) error {
	res, err := r.db.q(ctx).ExecContext(ctx,
		`INSERT INTO categories (name, created_at) VALUES (?, ?)`, c.Name, c.CreatedAt.Unix())
	if isUniqueViolation(err) {
		return domain.Invalid("Такая категория уже есть")
	}
	if err != nil {
		return err
	}
	c.ID, err = res.LastInsertId()
	return err
}

func (r *CategoryRepo) Rename(ctx context.Context, c *domain.Category) error {
	res, err := r.db.q(ctx).ExecContext(ctx, `UPDATE categories SET name = ? WHERE id = ?`, c.Name, c.ID)
	if isUniqueViolation(err) {
		return domain.Invalid("Такая категория уже есть")
	}
	return mustAffect(res, err, domain.ErrNotFound)
}

func (r *CategoryRepo) Delete(ctx context.Context, id int64) error {
	res, err := r.db.q(ctx).ExecContext(ctx, `DELETE FROM categories WHERE id = ?`, id)
	return mustAffect(res, err, domain.ErrNotFound)
}
