package usecase

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"eclat/internal/domain"
)

type CheckoutInput struct {
	CustomerName string
	Phone        string
	Address      string
	// ClientIP — адрес покупателя; нужен только при оформлении, для лимита
	// неоплаченных заказов. Пустой — лимит не проверяется.
	ClientIP string
}

// normalize обрезает пробелы и проверяет контакты получателя.
// Обязательны только имя и телефон: адрес можно уточнить по телефону.
func (in *CheckoutInput) normalize() error {
	in.CustomerName = strings.TrimSpace(in.CustomerName)
	in.Phone = strings.TrimSpace(in.Phone)
	in.Address = strings.TrimSpace(in.Address)
	switch {
	case in.CustomerName == "" || utf8.RuneCountInString(in.CustomerName) > 200:
		return domain.Invalid("Укажите имя получателя")
	case in.Phone == "":
		return domain.Invalid("Укажите телефон")
	case !validPhone(in.Phone):
		return domain.Invalid("Проверьте телефон: в номере должно быть от 10 до 15 цифр")
	case utf8.RuneCountInString(in.Address) > 500:
		return domain.Invalid("Адрес доставки слишком длинный")
	}
	return nil
}

// validPhone пропускает номер в любом привычном написании: «+7 (700) 000-00-00», «87000000000».
// Телефон — единственный способ связаться с покупателем, поэтому мусор не принимаем.
func validPhone(phone string) bool {
	if len(phone) > 30 {
		return false
	}
	digits := 0
	for _, r := range phone {
		switch {
		case r >= '0' && r <= '9':
			digits++
		case !strings.ContainsRune("+-() ", r):
			return false
		}
	}
	return digits >= 10 && digits <= 15
}

// OrderUpdate — правка заказа покупателем: контакты и количество в позициях.
type OrderUpdate struct {
	CheckoutInput
	// Quantities: id позиции → новое количество; 0 убирает позицию.
	// Позиции, которых здесь нет, не меняются.
	Quantities map[int64]int
}

// MaxUnpaidOrdersPerIP — сколько заказов со статусом «Новый» может одновременно
// держать один адрес. Каждый такой заказ бронирует товар, поэтому без предела
// один посетитель мог бы забронировать весь склад.
const MaxUnpaidOrdersPerIP = 3

const errOrderLocked = "Заказ уже в работе — изменить или отменить его нельзя. Свяжитесь с магазином"

type OrderService struct {
	orders   OrderRepository
	cart     CartRepository
	products ProductRepository
	tx       Transactor
}

func NewOrderService(orders OrderRepository, cart CartRepository, products ProductRepository, tx Transactor) *OrderService {
	return &OrderService{orders: orders, cart: cart, products: products, tx: tx}
}

var idempotencyKeyRe = regexp.MustCompile(`^[A-Za-z0-9_-]{16,64}$`)

// Checkout превращает корзину в заказ: списывает остатки, фиксирует цены
// и очищает корзину — всё в одной транзакции.
//
// Операция идемпотентна по key: повтор с тем же ключом (двойной клик, повтор
// после обрыва сети) возвращает уже созданный заказ и replayed == true.
// Цены и сумма всегда берутся из БД, клиент на них не влияет.
func (s *OrderService) Checkout(ctx context.Context, userID int64, key string, in CheckoutInput) (order *domain.Order, replayed bool, err error) {
	if !idempotencyKeyRe.MatchString(key) {
		return nil, false, domain.Invalid("Некорректный ключ идемпотентности")
	}
	if err := in.normalize(); err != nil {
		return nil, false, err
	}

	// Транзакция сразу берёт блокировку на запись, поэтому два одновременных
	// запроса с одним ключом выполняются по очереди: второй увидит заказ первого.
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		existing, err := s.orders.GetByIdempotencyKey(ctx, userID, key)
		if err == nil {
			order, replayed = existing, true
			return nil
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return err
		}

		if in.ClientIP != "" {
			unpaid, err := s.orders.CountNewByIP(ctx, in.ClientIP)
			if err != nil {
				return err
			}
			if unpaid >= MaxUnpaidOrdersPerIP {
				return domain.ErrTooManyOrders
			}
		}

		items, err := s.cart.Items(ctx, userID)
		if err != nil {
			return err
		}
		if len(items) == 0 {
			return domain.ErrEmptyCart
		}
		order = &domain.Order{
			UserID:         userID,
			Status:         domain.OrderNew,
			CustomerName:   in.CustomerName,
			Phone:          in.Phone,
			Address:        in.Address,
			IdempotencyKey: key,
			ClientIP:       in.ClientIP,
			CreatedAt:      time.Now(),
		}
		for _, it := range items {
			if !it.Product.Visible() {
				return domain.Invalid("Товар «" + it.Product.Name + "» больше не продаётся, уберите его из корзины")
			}
			if err := s.products.DecreaseStock(ctx, it.Product.ID, it.Quantity); err != nil {
				return err
			}
			id := it.Product.ID
			order.Items = append(order.Items, domain.OrderItem{
				ProductID:  &id,
				Name:       it.Product.Name,
				PriceMinor: it.Product.FinalPriceMinor(),
				Quantity:   it.Quantity,
			})
			order.TotalMinor += it.Product.FinalPriceMinor() * int64(it.Quantity)
		}
		if err := s.orders.Create(ctx, order); err != nil {
			return err
		}
		return s.cart.Clear(ctx, userID)
	})
	if err != nil {
		return nil, false, err
	}
	return order, replayed, nil
}

func (s *OrderService) ListMine(ctx context.Context, userID int64) ([]domain.Order, error) {
	return s.orders.ListByUser(ctx, userID)
}

func (s *OrderService) ListAll(ctx context.Context) ([]domain.Order, error) {
	return s.orders.ListAll(ctx)
}

// ReservedQuantities показывает, сколько штук каждого товара забронировано
// неоплаченными заказами (статус «Новый»): id товара → количество.
func (s *OrderService) ReservedQuantities(ctx context.Context) (map[int64]int, error) {
	return s.orders.ReservedQuantities(ctx)
}

// Get отдаёт заказ владельцу или администратору; чужой заказ выглядит как несуществующий.
func (s *OrderService) Get(ctx context.Context, viewer *domain.User, id int64) (*domain.Order, error) {
	o, err := s.orders.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if o.UserID != viewer.ID && !viewer.IsAdmin() {
		return nil, domain.ErrNotFound
	}
	return o, nil
}

// SetStatus меняет статус заказа. Отмена возвращает товары на склад и необратима.
func (s *OrderService) SetStatus(ctx context.Context, id int64, status domain.OrderStatus) (*domain.Order, error) {
	if !status.Valid() {
		return nil, domain.Invalid("Неизвестный статус заказа")
	}
	var order *domain.Order
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		o, err := s.orders.GetByID(ctx, id)
		if err != nil {
			return err
		}
		order = o
		if o.Status == status {
			return nil
		}
		if o.Status == domain.OrderCancelled {
			return domain.Invalid("Отменённый заказ нельзя изменить")
		}
		if status == domain.OrderCancelled {
			for _, it := range o.Items {
				if it.ProductID == nil {
					continue
				}
				if err := s.products.IncreaseStock(ctx, *it.ProductID, it.Quantity); err != nil {
					return err
				}
			}
		}
		o.Status = status
		return s.orders.UpdateStatus(ctx, id, status)
	})
	if err != nil {
		return nil, err
	}
	return order, nil
}

// Delete стирает заказ безвозвратно (только администратор). Если заказ ещё «Новый»,
// его бронь возвращается на склад; у оплаченных и отправленных товар уже ушёл
// покупателю, у отменённых — уже возвращён.
func (s *OrderService) Delete(ctx context.Context, id int64) error {
	return s.tx.WithinTx(ctx, func(ctx context.Context) error {
		o, err := s.orders.GetByID(ctx, id)
		if err != nil {
			return err
		}
		if o.Status == domain.OrderNew {
			for _, it := range o.Items {
				if it.ProductID == nil {
					continue
				}
				if err := s.products.IncreaseStock(ctx, *it.ProductID, it.Quantity); err != nil {
					return err
				}
			}
		}
		return s.orders.Delete(ctx, id)
	})
}

// CancelUnpaid отменяет заказы, которые остаются «Новыми» дольше olderThan:
// товар возвращается на склад. Возвращает число отменённых заказов.
func (s *OrderService) CancelUnpaid(ctx context.Context, olderThan time.Duration) (int, error) {
	ids, err := s.orders.NewCreatedBefore(ctx, time.Now().Add(-olderThan))
	if err != nil {
		return 0, err
	}
	cancelled := 0
	for _, id := range ids {
		err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
			// Статус перепроверяем внутри транзакции: заказ могли оплатить,
			// пока до него дошла очередь.
			o, err := s.orders.GetByID(ctx, id)
			if err != nil || o.Status != domain.OrderNew {
				return err
			}
			if _, err := s.SetStatus(ctx, id, domain.OrderCancelled); err != nil {
				return err
			}
			cancelled++
			return nil
		})
		if err != nil {
			return cancelled, err
		}
	}
	return cancelled, nil
}

// Update меняет заказ по просьбе покупателя, пока заказ редактируемый (Order.Editable).
// Цены позиций остаются теми, что были при оформлении; остатки на складе
// корректируются на разницу в количестве; сумма пересчитывается на сервере.
func (s *OrderService) Update(ctx context.Context, userID, id int64, in OrderUpdate) (*domain.Order, error) {
	if err := in.normalize(); err != nil {
		return nil, err
	}
	var order *domain.Order
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		o, err := s.editableOrder(ctx, userID, id)
		if err != nil {
			return err
		}
		var (
			kept    []domain.OrderItem
			removed []int64
			matched int
			total   int64
		)
		for _, it := range o.Items {
			qty, changed := in.Quantities[it.ID]
			if changed {
				matched++
			} else {
				qty = it.Quantity
			}
			if qty < 0 {
				return domain.Invalid("Количество не может быть отрицательным")
			}
			if err := s.adjustStock(ctx, it, qty-it.Quantity); err != nil {
				return err
			}
			if qty == 0 {
				removed = append(removed, it.ID)
				continue
			}
			it.Quantity = qty
			kept = append(kept, it)
			total += it.PriceMinor * int64(qty)
		}
		if matched != len(in.Quantities) {
			return domain.Invalid("В заказе нет такой позиции")
		}
		if len(kept) == 0 {
			return domain.Invalid("В заказе должен остаться хотя бы один товар. Если он не нужен — отмените заказ")
		}
		o.CustomerName, o.Phone, o.Address = in.CustomerName, in.Phone, in.Address
		o.Items, o.TotalMinor = kept, total
		order = o
		return s.orders.Update(ctx, o, removed)
	})
	if err != nil {
		return nil, err
	}
	return order, nil
}

// adjustStock списывает (delta > 0) или возвращает (delta < 0) остаток товара позиции.
func (s *OrderService) adjustStock(ctx context.Context, it domain.OrderItem, delta int) error {
	switch {
	case delta == 0:
		return nil
	case delta < 0:
		if it.ProductID == nil {
			return nil // товар удалён навсегда, возвращать некуда
		}
		return s.products.IncreaseStock(ctx, *it.ProductID, -delta)
	}
	gone := domain.Invalid("Товар «" + it.Name + "» больше не продаётся — увеличить количество нельзя")
	if it.ProductID == nil {
		return gone
	}
	p, err := s.products.GetByID(ctx, *it.ProductID)
	if errors.Is(err, domain.ErrNotFound) || (err == nil && !p.Visible()) {
		return gone
	}
	if err != nil {
		return err
	}
	return s.products.DecreaseStock(ctx, p.ID, delta)
}

// Cancel отменяет заказ по просьбе покупателя, пока заказ редактируемый.
// Повторная отмена ничего не делает.
func (s *OrderService) Cancel(ctx context.Context, userID, id int64) (*domain.Order, error) {
	var order *domain.Order
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		o, err := s.orders.GetByID(ctx, id)
		if err != nil {
			return err
		}
		if o.UserID != userID {
			return domain.ErrNotFound
		}
		if o.Status != domain.OrderCancelled && !o.Editable() {
			return domain.Invalid(errOrderLocked)
		}
		order, err = s.SetStatus(ctx, id, domain.OrderCancelled)
		return err
	})
	if err != nil {
		return nil, err
	}
	return order, nil
}

// editableOrder возвращает заказ покупателя, если его ещё можно менять.
// Чужой заказ выглядит как несуществующий.
func (s *OrderService) editableOrder(ctx context.Context, userID, id int64) (*domain.Order, error) {
	o, err := s.orders.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if o.UserID != userID {
		return nil, domain.ErrNotFound
	}
	if !o.Editable() {
		return nil, domain.Invalid(errOrderLocked)
	}
	return o, nil
}
