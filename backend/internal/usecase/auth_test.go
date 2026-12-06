package usecase_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"eclat/internal/domain"
	"eclat/internal/repository/sqlite"
	"eclat/internal/security"
	"eclat/internal/usecase"
)

// Гость, от которого не осталось ни сессии, ни заказов, удаляется при уборке;
// гость с заказом остаётся, иначе заказ потерял бы владельца.
func TestCleanupRemovesStaleGuests(t *testing.T) {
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
	// Отрицательный срок жизни: сессии истекают сразу.
	auth := usecase.NewAuthService(users, sqlite.NewSessionRepo(db), security.BcryptHasher{}, -time.Minute)

	tea := &domain.Product{PublicID: "tea", Name: "Чай", PriceMinor: 15000, Stock: 5, Active: true, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	if err := products.Create(ctx, tea); err != nil {
		t.Fatal(err)
	}
	idle, _, err := auth.StartGuest(ctx)
	if err != nil {
		t.Fatal(err)
	}
	buyer, _, err := auth.StartGuest(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range []*domain.User{idle, buyer} {
		if err := cart.SetItem(ctx, u.ID, tea.ID, 1); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := orders.Checkout(ctx, buyer.ID, "cleanup-key-00000001", usecase.CheckoutInput{CustomerName: "Иван", Phone: "87000000000"}); err != nil {
		t.Fatal(err)
	}

	if err := auth.CleanupSessions(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := users.GetByID(ctx, idle.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("гость без заказов: got %v, want ErrNotFound", err)
	}
	if _, err := users.GetByID(ctx, buyer.ID); err != nil {
		t.Fatalf("гость с заказом удалён: %v", err)
	}
}
