package sqlite

import (
	"context"
	"time"

	"eclat/internal/domain"
)

const orderListLimit = 200

type OrderRepo struct{ db *DB }

func NewOrderRepo(db *DB) *OrderRepo { return &OrderRepo{db: db} }

// Create вставляет заказ и его позиции; вызывается внутри транзакции use case.
func (r *OrderRepo) Create(ctx context.Context, o *domain.Order) error {
	res, err := r.db.q(ctx).ExecContext(ctx,
		`INSERT INTO orders (user_id, status, total_minor, customer_name, phone, address, idempotency_key, client_ip, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		o.UserID, string(o.Status), o.TotalMinor, o.CustomerName, o.Phone, o.Address, o.IdempotencyKey, o.ClientIP, o.CreatedAt.Unix())
	if err != nil {
		return err
	}
	if o.ID, err = res.LastInsertId(); err != nil {
		return err
	}
	for i := range o.Items {
		it := &o.Items[i]
		res, err := r.db.q(ctx).ExecContext(ctx,
			`INSERT INTO order_items (order_id, product_id, name, price_minor, quantity) VALUES (?, ?, ?, ?, ?)`,
			o.ID, it.ProductID, it.Name, it.PriceMinor, it.Quantity)
		if err != nil {
			return err
		}
		if it.ID, err = res.LastInsertId(); err != nil {
			return err
		}
	}
	return nil
}

func (r *OrderRepo) GetByID(ctx context.Context, id int64) (*domain.Order, error) {
	orders, err := r.list(ctx, `id = ?`, id)
	if err != nil {
		return nil, err
	}
	if len(orders) == 0 {
		return nil, domain.ErrNotFound
	}
	return &orders[0], nil
}

func (r *OrderRepo) GetByIdempotencyKey(ctx context.Context, userID int64, key string) (*domain.Order, error) {
	orders, err := r.list(ctx, `user_id = ? AND idempotency_key = ?`, userID, key)
	if err != nil {
		return nil, err
	}
	if len(orders) == 0 {
		return nil, domain.ErrNotFound
	}
	return &orders[0], nil
}

func (r *OrderRepo) ListByUser(ctx context.Context, userID int64) ([]domain.Order, error) {
	return r.list(ctx, `user_id = ?`, userID)
}

func (r *OrderRepo) ListAll(ctx context.Context) ([]domain.Order, error) {
	return r.list(ctx, `1 = 1`)
}

func (r *OrderRepo) CountNewByIP(ctx context.Context, ip string) (int, error) {
	var n int
	err := r.db.q(ctx).QueryRowContext(ctx,
		`SELECT COUNT(*) FROM orders WHERE status = ? AND client_ip = ?`, string(domain.OrderNew), ip).Scan(&n)
	return n, err
}

func (r *OrderRepo) NewCreatedBefore(ctx context.Context, t time.Time) ([]int64, error) {
	rows, err := r.db.q(ctx).QueryContext(ctx,
		`SELECT id FROM orders WHERE status = ? AND created_at < ? ORDER BY id LIMIT ?`,
		string(domain.OrderNew), t.Unix(), orderListLimit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (r *OrderRepo) ReservedQuantities(ctx context.Context) (map[int64]int, error) {
	rows, err := r.db.q(ctx).QueryContext(ctx,
		`SELECT oi.product_id, SUM(oi.quantity)
		 FROM order_items oi JOIN orders o ON o.id = oi.order_id
		 WHERE o.status = ? AND oi.product_id IS NOT NULL
		 GROUP BY oi.product_id`, string(domain.OrderNew))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	reserved := map[int64]int{}
	for rows.Next() {
		var (
			productID int64
			qty       int
		)
		if err := rows.Scan(&productID, &qty); err != nil {
			return nil, err
		}
		reserved[productID] = qty
	}
	return reserved, rows.Err()
}

func (r *OrderRepo) UpdateStatus(ctx context.Context, id int64, status domain.OrderStatus) error {
	res, err := r.db.q(ctx).ExecContext(ctx, `UPDATE orders SET status = ? WHERE id = ?`, string(status), id)
	return mustAffect(res, err, domain.ErrNotFound)
}

func (r *OrderRepo) Delete(ctx context.Context, id int64) error {
	// Позиции удаляются каскадом.
	res, err := r.db.q(ctx).ExecContext(ctx, `DELETE FROM orders WHERE id = ?`, id)
	return mustAffect(res, err, domain.ErrNotFound)
}

func (r *OrderRepo) Update(ctx context.Context, o *domain.Order, removedItemIDs []int64) error {
	res, err := r.db.q(ctx).ExecContext(ctx,
		`UPDATE orders SET customer_name = ?, phone = ?, address = ?, total_minor = ? WHERE id = ?`,
		o.CustomerName, o.Phone, o.Address, o.TotalMinor, o.ID)
	if err := mustAffect(res, err, domain.ErrNotFound); err != nil {
		return err
	}
	for _, it := range o.Items {
		if _, err := r.db.q(ctx).ExecContext(ctx,
			`UPDATE order_items SET quantity = ? WHERE id = ? AND order_id = ?`, it.Quantity, it.ID, o.ID); err != nil {
			return err
		}
	}
	for _, id := range removedItemIDs {
		if _, err := r.db.q(ctx).ExecContext(ctx,
			`DELETE FROM order_items WHERE id = ? AND order_id = ?`, id, o.ID); err != nil {
			return err
		}
	}
	return nil
}

// list принимает условие where только из констант этого файла;
// все значения передаются параметрами (?), а не подставляются в текст запроса.
func (r *OrderRepo) list(ctx context.Context, where string, args ...any) ([]domain.Order, error) {
	orders, err := r.scanOrders(ctx, where, args...)
	if err != nil {
		return nil, err
	}
	// Позиции грузим после закрытия rows: внутри транзакции соединение одно.
	for i := range orders {
		if orders[i].Items, err = r.items(ctx, orders[i].ID); err != nil {
			return nil, err
		}
	}
	return orders, nil
}

func (r *OrderRepo) scanOrders(ctx context.Context, where string, args ...any) ([]domain.Order, error) {
	rows, err := r.db.q(ctx).QueryContext(ctx,
		`SELECT id, user_id, status, total_minor, customer_name, phone, address, idempotency_key, client_ip, created_at
		 FROM orders WHERE `+where+` ORDER BY id DESC LIMIT ?`, append(args, orderListLimit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	orders := []domain.Order{}
	for rows.Next() {
		var (
			o       domain.Order
			status  string
			created int64
		)
		if err := rows.Scan(&o.ID, &o.UserID, &status, &o.TotalMinor, &o.CustomerName, &o.Phone, &o.Address, &o.IdempotencyKey, &o.ClientIP, &created); err != nil {
			return nil, err
		}
		o.Status = domain.OrderStatus(status)
		o.CreatedAt = time.Unix(created, 0)
		orders = append(orders, o)
	}
	return orders, rows.Err()
}

func (r *OrderRepo) items(ctx context.Context, orderID int64) ([]domain.OrderItem, error) {
	rows, err := r.db.q(ctx).QueryContext(ctx,
		`SELECT id, product_id, name, price_minor, quantity FROM order_items WHERE order_id = ? ORDER BY id`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []domain.OrderItem{}
	for rows.Next() {
		var it domain.OrderItem
		if err := rows.Scan(&it.ID, &it.ProductID, &it.Name, &it.PriceMinor, &it.Quantity); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}
