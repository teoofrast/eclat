package usecase_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"eclat/internal/domain"
	"eclat/internal/repository/sqlite"
	"eclat/internal/usecase"
)

// Проверяем главный денежный сценарий на настоящей SQLite:
// заказ списывает остаток и чистит корзину, нехватка товара откатывает всё,
// отмена возвращает остаток.
func TestCheckoutAndCancel(t *testing.T) {
	ctx := context.Background()
	db, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	users := sqlite.NewUserRepo(db)
	products := sqlite.NewProductRepo(db)
	cartRepo := sqlite.NewCartRepo(db)
	cart := usecase.NewCartService(cartRepo, products)
	orders := usecase.NewOrderService(sqlite.NewOrderRepo(db), cartRepo, products, db)

	u := &domain.User{Email: "a@b.c", PasswordHash: "x", Role: domain.RoleCustomer, CreatedAt: time.Now()}
	if err := users.Create(ctx, u); err != nil {
		t.Fatal(err)
	}
	if err := users.Create(ctx, &domain.User{Email: "a@b.c", PasswordHash: "x", Role: domain.RoleCustomer}); !errors.Is(err, domain.ErrEmailTaken) {
		t.Fatalf("duplicate email: got %v, want ErrEmailTaken", err)
	}

	tea := &domain.Product{PublicID: "tea", Name: "Чай", PriceMinor: 15000, Stock: 5, Active: true, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	cup := &domain.Product{PublicID: "cup", Name: "Чашка", PriceMinor: 40000, Stock: 1, Active: true, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	for _, p := range []*domain.Product{tea, cup} {
		if err := products.Create(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	stock := func(id int64) int {
		t.Helper()
		p, err := products.GetByID(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return p.Stock
	}
	in := usecase.CheckoutInput{CustomerName: "Иван", Phone: "+7 900 000-00-00", Address: "Москва"}

	const key = "test-key-0123456789"
	if _, _, err := orders.Checkout(ctx, u.ID, "short", in); err == nil {
		t.Fatal("bad idempotency key accepted")
	}
	if _, _, err := orders.Checkout(ctx, u.ID, key, in); !errors.Is(err, domain.ErrEmptyCart) {
		t.Fatalf("empty cart: got %v", err)
	}
	if err := cart.SetItem(ctx, u.ID, tea.ID, 6); !errors.Is(err, domain.ErrInsufficientStock) {
		t.Fatalf("over stock: got %v", err)
	}

	// Чашку раскупили, пока она лежала в корзине: заказ не проходит целиком.
	if err := cart.SetItem(ctx, u.ID, tea.ID, 2); err != nil {
		t.Fatal(err)
	}
	if err := cart.SetItem(ctx, u.ID, cup.ID, 1); err != nil {
		t.Fatal(err)
	}
	if err := products.DecreaseStock(ctx, cup.ID, 1); err != nil {
		t.Fatal(err)
	}
	if _, _, err := orders.Checkout(ctx, u.ID, key, in); !errors.Is(err, domain.ErrInsufficientStock) {
		t.Fatalf("sold out: got %v", err)
	}
	if got := stock(tea.ID); got != 5 {
		t.Fatalf("stock after rolled back checkout = %d, want 5", got)
	}

	if err := cart.RemoveItem(ctx, u.ID, cup.ID); err != nil {
		t.Fatal(err)
	}
	o, replayed, err := orders.Checkout(ctx, u.ID, key, in)
	if err != nil || replayed {
		t.Fatalf("checkout: replayed=%v err=%v", replayed, err)
	}
	if o.TotalMinor != 30000 || len(o.Items) != 1 {
		t.Fatalf("order = %+v", o)
	}
	if got := stock(tea.ID); got != 3 {
		t.Fatalf("stock after checkout = %d, want 3", got)
	}
	if items, _ := cart.Items(ctx, u.ID); len(items) != 0 {
		t.Fatalf("cart not cleared: %v", items)
	}

	// Повтор с тем же ключом (даже с новым товаром в корзине) возвращает
	// тот же заказ и ничего не списывает.
	if err := cart.SetItem(ctx, u.ID, tea.ID, 1); err != nil {
		t.Fatal(err)
	}
	again, replayed, err := orders.Checkout(ctx, u.ID, key, in)
	if err != nil || !replayed || again.ID != o.ID {
		t.Fatalf("replay: order=%+v replayed=%v err=%v", again, replayed, err)
	}
	if got := stock(tea.ID); got != 3 {
		t.Fatalf("stock after replay = %d, want 3", got)
	}
	if err := cart.RemoveItem(ctx, u.ID, tea.ID); err != nil {
		t.Fatal(err)
	}

	stranger := &domain.User{ID: u.ID + 100, Role: domain.RoleCustomer}
	if _, err := orders.Get(ctx, stranger, o.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("foreign order: got %v, want ErrNotFound", err)
	}

	if _, err := orders.SetStatus(ctx, o.ID, domain.OrderCancelled); err != nil {
		t.Fatal(err)
	}
	if got := stock(tea.ID); got != 5 {
		t.Fatalf("stock after cancel = %d, want 5", got)
	}
	var invalid *domain.ValidationError
	if _, err := orders.SetStatus(ctx, o.ID, domain.OrderPaid); !errors.As(err, &invalid) {
		t.Fatalf("reopen cancelled: got %v", err)
	}
}

type shop struct {
	users    *sqlite.UserRepo
	products *sqlite.ProductRepo
	cart     *usecase.CartService
	orders   *usecase.OrderService
}

func newShop(t *testing.T) shop {
	t.Helper()
	db, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	products := sqlite.NewProductRepo(db)
	cartRepo := sqlite.NewCartRepo(db)
	return shop{
		users:    sqlite.NewUserRepo(db),
		products: products,
		cart:     usecase.NewCartService(cartRepo, products),
		orders:   usecase.NewOrderService(sqlite.NewOrderRepo(db), cartRepo, products, db),
	}
}

func (s shop) user(t *testing.T, email string) *domain.User {
	t.Helper()
	u := &domain.User{Email: email, PasswordHash: "x", Role: domain.RoleCustomer, CreatedAt: time.Now()}
	if err := s.users.Create(context.Background(), u); err != nil {
		t.Fatal(err)
	}
	return u
}

func (s shop) product(t *testing.T, name string, stock int) *domain.Product {
	t.Helper()
	p := &domain.Product{PublicID: name, Name: name, PriceMinor: 15000, Stock: stock, Active: true, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	if err := s.products.Create(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	return p
}

func (s shop) stock(t *testing.T, id int64) int {
	t.Helper()
	p, err := s.products.GetByID(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return p.Stock
}

var checkoutInput = usecase.CheckoutInput{CustomerName: "Иван", Phone: "+7 700 000 00 00", Address: "Алматы"}

// Несколько покупателей одновременно заказывают последний экземпляр:
// заказ достаётся ровно одному, остальные получают «нет на складе».
func TestLastItemGoesToOneBuyer(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	ring := s.product(t, "ring", 1)

	const buyers = 8
	users := make([]*domain.User, buyers)
	for i := range users {
		users[i] = s.user(t, fmt.Sprintf("buyer%d@test.local", i))
		if err := s.cart.SetItem(ctx, users[i].ID, ring.ID, 1); err != nil {
			t.Fatal(err)
		}
	}

	errs := make([]error, buyers)
	var wg sync.WaitGroup
	for i := range users {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, errs[i] = s.orders.Checkout(ctx, users[i].ID, fmt.Sprintf("concurrent-key-%04d", i), checkoutInput)
		}()
	}
	wg.Wait()

	won := 0
	for i, err := range errs {
		switch {
		case err == nil:
			won++
		case !errors.Is(err, domain.ErrInsufficientStock):
			t.Errorf("buyer %d: %v, want ErrInsufficientStock", i, err)
		}
	}
	if won != 1 {
		t.Fatalf("заказ оформили %d покупателей, want 1", won)
	}
	if got := s.stock(t, ring.ID); got != 0 {
		t.Fatalf("stock = %d, want 0", got)
	}
}

// Один покупатель дважды одновременно жмёт «Оформить» с одним ключом:
// создаётся один заказ, товар списывается один раз.
func TestConcurrentReplayCreatesOneOrder(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	tea := s.product(t, "tea", 5)
	u := s.user(t, "buyer@test.local")
	if err := s.cart.SetItem(ctx, u.ID, tea.ID, 2); err != nil {
		t.Fatal(err)
	}

	const attempts = 6
	ids := make([]int64, attempts)
	var wg sync.WaitGroup
	for i := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			o, _, err := s.orders.Checkout(ctx, u.ID, "double-click-key-0001", checkoutInput)
			if err != nil {
				t.Errorf("attempt %d: %v", i, err)
				return
			}
			ids[i] = o.ID
		}()
	}
	wg.Wait()
	for _, id := range ids {
		if id != ids[0] {
			t.Fatalf("созданы разные заказы: %v", ids)
		}
	}
	if got := s.stock(t, tea.ID); got != 3 {
		t.Fatalf("stock = %d, want 3 (списано один раз)", got)
	}
}

// Неоплаченный заказ отменяется по истечении срока, оплаченный — нет;
// с одного адреса нельзя держать больше MaxUnpaidOrdersPerIP неоплаченных заказов.
func TestUnpaidOrdersExpireAndAreLimitedPerIP(t *testing.T) {
	ctx := context.Background()
	s := newShop(t)
	tea := s.product(t, "tea", 10)
	u := s.user(t, "buyer@test.local")
	in := checkoutInput
	in.ClientIP = "203.0.113.7"
	checkout := func(n int, in usecase.CheckoutInput) (*domain.Order, error) {
		t.Helper()
		if err := s.cart.SetItem(ctx, u.ID, tea.ID, 1); err != nil {
			t.Fatal(err)
		}
		o, _, err := s.orders.Checkout(ctx, u.ID, fmt.Sprintf("expire-key-%08d", n), in)
		return o, err
	}

	var first *domain.Order
	for i := range usecase.MaxUnpaidOrdersPerIP {
		o, err := checkout(i, in)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = o
		}
	}
	if _, err := checkout(100, in); !errors.Is(err, domain.ErrTooManyOrders) {
		t.Fatalf("сверх лимита: got %v, want ErrTooManyOrders", err)
	}
	// Повтор уже оформленного заказа под лимит не попадает, другой адрес — тоже.
	if _, replayed, err := s.orders.Checkout(ctx, u.ID, "expire-key-00000000", in); err != nil || !replayed {
		t.Fatalf("replay: replayed=%v err=%v", replayed, err)
	}
	other := in
	other.ClientIP = "203.0.113.8"
	if _, err := checkout(101, other); err != nil {
		t.Fatal(err)
	}
	// Оплаченный заказ освобождает место.
	if _, err := s.orders.SetStatus(ctx, first.ID, domain.OrderPaid); err != nil {
		t.Fatal(err)
	}
	if _, err := checkout(102, in); err != nil {
		t.Fatal(err)
	}
	if got := s.stock(t, tea.ID); got != 5 {
		t.Fatalf("stock = %d, want 5", got)
	}

	// Срок ещё не вышел — ничего не отменяется.
	if n, err := s.orders.CancelUnpaid(ctx, time.Hour); err != nil || n != 0 {
		t.Fatalf("раньше срока: cancelled=%d err=%v", n, err)
	}
	// Срок вышел: отменены все «Новые», оплаченный цел, товар вернулся один раз.
	if n, err := s.orders.CancelUnpaid(ctx, -time.Minute); err != nil || n != 4 {
		t.Fatalf("cancelled=%d err=%v, want 4", n, err)
	}
	if n, err := s.orders.CancelUnpaid(ctx, -time.Minute); err != nil || n != 0 {
		t.Fatalf("повтор: cancelled=%d err=%v", n, err)
	}
	if o, err := s.orders.Get(ctx, u, first.ID); err != nil || o.Status != domain.OrderPaid {
		t.Fatalf("оплаченный заказ: %+v, err %v", o, err)
	}
	if got := s.stock(t, tea.ID); got != 9 {
		t.Fatalf("stock = %d, want 9", got)
	}
}
