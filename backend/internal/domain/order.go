package domain

import "time"

type CartItem struct {
	Product  Product
	Quantity int
}

type OrderStatus string

const (
	OrderNew       OrderStatus = "new"
	OrderPaid      OrderStatus = "paid"
	OrderShipped   OrderStatus = "shipped"
	OrderCompleted OrderStatus = "completed"
	OrderCancelled OrderStatus = "cancelled"
)

func (s OrderStatus) Valid() bool {
	switch s {
	case OrderNew, OrderPaid, OrderShipped, OrderCompleted, OrderCancelled:
		return true
	}
	return false
}

type Order struct {
	ID           int64
	UserID       int64
	Status       OrderStatus
	TotalMinor   int64
	CustomerName string
	Phone        string
	Address      string
	// IdempotencyKey присылает клиент; он уникален в пределах пользователя.
	IdempotencyKey string
	// ClientIP — адрес, с которого оформлен заказ; пуст, если неизвестен.
	ClientIP  string
	Items     []OrderItem
	CreatedAt time.Time
}

// Editable сообщает, может ли покупатель ещё менять или отменить заказ:
// только пока магазин не взял его в работу.
func (o *Order) Editable() bool { return o.Status == OrderNew }

// OrderItem — снимок товара на момент заказа: название и цена не меняются,
// даже если товар потом отредактировали или удалили (тогда ProductID == nil).
type OrderItem struct {
	ID         int64
	ProductID  *int64
	Name       string
	PriceMinor int64
	Quantity   int
}
