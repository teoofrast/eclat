package sqlite

import (
	"context"

	"eclat/internal/domain"
)

type CartRepo struct{ db *DB }

func NewCartRepo(db *DB) *CartRepo { return &CartRepo{db: db} }

func (r *CartRepo) Items(ctx context.Context, userID int64) ([]domain.CartItem, error) {
	rows, err := r.db.q(ctx).QueryContext(ctx,
		`SELECT `+productColumns+`, c.quantity
		 FROM cart_items c JOIN products p ON p.id = c.product_id
		 WHERE c.user_id = ? ORDER BY p.id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []domain.CartItem{}
	for rows.Next() {
		var it domain.CartItem
		dest, finish := productDest(&it.Product)
		if err := rows.Scan(append(dest, &it.Quantity)...); err != nil {
			return nil, err
		}
		finish()
		items = append(items, it)
	}
	return items, rows.Err()
}

func (r *CartRepo) Set(ctx context.Context, userID, productID int64, qty int) error {
	_, err := r.db.q(ctx).ExecContext(ctx,
		`INSERT INTO cart_items (user_id, product_id, quantity) VALUES (?, ?, ?)
		 ON CONFLICT (user_id, product_id) DO UPDATE SET quantity = excluded.quantity`,
		userID, productID, qty)
	return err
}

func (r *CartRepo) Remove(ctx context.Context, userID, productID int64) error {
	_, err := r.db.q(ctx).ExecContext(ctx,
		`DELETE FROM cart_items WHERE user_id = ? AND product_id = ?`, userID, productID)
	return err
}

func (r *CartRepo) Clear(ctx context.Context, userID int64) error {
	_, err := r.db.q(ctx).ExecContext(ctx, `DELETE FROM cart_items WHERE user_id = ?`, userID)
	return err
}
