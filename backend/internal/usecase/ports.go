// Package usecase содержит бизнес-логику магазина. Зависит только от domain;
// всё внешнее (БД, файлы, хэширование) подключается через интерфейсы ниже.
package usecase

import (
	"context"
	"io"
	"time"

	"eclat/internal/domain"
)

type UserRepository interface {
	// Create заполняет u.ID. Возвращает domain.ErrEmailTaken, если email занят.
	Create(ctx context.Context, u *domain.User) error
	GetByID(ctx context.Context, id int64) (*domain.User, error)
	GetByEmail(ctx context.Context, email string) (*domain.User, error)
	// UpgradeGuest превращает гостя в покупателя с email и паролем; корзина и заказы
	// остаются при нём. domain.ErrEmailTaken, если email занят.
	UpgradeGuest(ctx context.Context, id int64, email, passwordHash string) error
	// MergeGuest переносит корзину и заказы гостя пользователю intoID и удаляет гостя.
	MergeGuest(ctx context.Context, guestID, intoID int64) error
	// DeleteStaleGuests удаляет гостей без сессий и без заказов.
	DeleteStaleGuests(ctx context.Context) error
}

type SessionRepository interface {
	Create(ctx context.Context, s *domain.Session) error
	GetByTokenHash(ctx context.Context, hash string) (*domain.Session, error)
	Delete(ctx context.Context, hash string) error
	DeleteExpired(ctx context.Context, now time.Time) error
}

type ProductFilter struct {
	Query      string
	OnlyActive bool  // только видимые покупателям: активные и не удалённые
	CategoryID int64 // 0 — товары всех категорий
	Limit      int
	Offset     int
}

type CategoryRepository interface {
	// List возвращает категории по алфавиту.
	List(ctx context.Context) ([]domain.Category, error)
	// Create и Rename возвращают ошибку валидации, если название занято.
	Create(ctx context.Context, c *domain.Category) error
	Rename(ctx context.Context, c *domain.Category) error
	Delete(ctx context.Context, id int64) error
}

type ProductRepository interface {
	// Create и Update возвращают ошибку валидации, если категории p.CategoryID нет.
	Create(ctx context.Context, p *domain.Product) error
	Update(ctx context.Context, p *domain.Product) error
	// SetDeleted помечает товар удалённым (at != nil) или восстанавливает его (nil).
	SetDeleted(ctx context.Context, id int64, at *time.Time) error
	// Delete стирает товар из базы безвозвратно.
	Delete(ctx context.Context, id int64) error
	GetByID(ctx context.Context, id int64) (*domain.Product, error)
	// AddImage добавляет фото в конец галереи, RemoveImage убирает его и возвращает
	// адрес файла, SetMainImage ставит фото первым. Все три обновляют главное фото
	// товара; domain.ErrNotFound, если у товара нет такого фото.
	AddImage(ctx context.Context, productID int64, url string) error
	RemoveImage(ctx context.Context, productID, imageID int64) (url string, err error)
	SetMainImage(ctx context.Context, productID, imageID int64) error
	// IDByPublicID находит числовой id по публичному; domain.ErrNotFound, если такого нет.
	IDByPublicID(ctx context.Context, publicID string) (int64, error)
	// List отдаёт товары от новых к старым; те, которых нет в наличии, — в конце.
	List(ctx context.Context, f ProductFilter) (items []domain.Product, total int, err error)
	// DecreaseStock атомарно списывает остаток; domain.ErrInsufficientStock, если не хватает.
	DecreaseStock(ctx context.Context, id int64, qty int) error
	IncreaseStock(ctx context.Context, id int64, qty int) error
}

type CartRepository interface {
	Items(ctx context.Context, userID int64) ([]domain.CartItem, error)
	Set(ctx context.Context, userID, productID int64, qty int) error
	Remove(ctx context.Context, userID, productID int64) error
	Clear(ctx context.Context, userID int64) error
}

type OrderRepository interface {
	Create(ctx context.Context, o *domain.Order) error
	GetByID(ctx context.Context, id int64) (*domain.Order, error)
	GetByIdempotencyKey(ctx context.Context, userID int64, key string) (*domain.Order, error)
	ListByUser(ctx context.Context, userID int64) ([]domain.Order, error)
	ListAll(ctx context.Context) ([]domain.Order, error)
	UpdateStatus(ctx context.Context, id int64, status domain.OrderStatus) error
	// Delete стирает заказ вместе с позициями безвозвратно.
	Delete(ctx context.Context, id int64) error
	// CountNewByIP — сколько заказов со статусом «Новый» оформлено с адреса ip.
	CountNewByIP(ctx context.Context, ip string) (int, error)
	// NewCreatedBefore — id заказов со статусом «Новый», оформленных раньше t.
	NewCreatedBefore(ctx context.Context, t time.Time) ([]int64, error)
	// ReservedQuantities: id товара → сколько штук лежит в заказах со статусом «Новый».
	ReservedQuantities(ctx context.Context) (map[int64]int, error)
	// Update сохраняет контакты, сумму и количество в позициях o.Items;
	// позиции с id из removedItemIDs удаляет.
	Update(ctx context.Context, o *domain.Order, removedItemIDs []int64) error
}

// Transactor выполняет fn в одной транзакции: все репозитории,
// вызванные с переданным ctx, работают внутри неё.
type Transactor interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}

type PasswordHasher interface {
	Hash(password string) (string, error)
	Matches(hash, password string) bool
}

type ImageStorage interface {
	// Save сохраняет картинку и возвращает её публичный URL.
	Save(ctx context.Context, r io.Reader) (url string, err error)
	Delete(ctx context.Context, url string) error
}
