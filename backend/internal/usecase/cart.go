package usecase

import (
	"context"

	"eclat/internal/domain"
)

type CartService struct {
	cart     CartRepository
	products ProductRepository
}

func NewCartService(cart CartRepository, products ProductRepository) *CartService {
	return &CartService{cart: cart, products: products}
}

func (s *CartService) Items(ctx context.Context, userID int64) ([]domain.CartItem, error) {
	return s.cart.Items(ctx, userID)
}

// SetItem задаёт количество товара в корзине (не прибавляет, а заменяет).
func (s *CartService) SetItem(ctx context.Context, userID, productID int64, qty int) error {
	if qty < 1 {
		return domain.Invalid("Количество должно быть не меньше 1")
	}
	p, err := s.products.GetByID(ctx, productID)
	if err != nil {
		return err
	}
	if !p.Visible() {
		return domain.ErrNotFound
	}
	if qty > p.Stock {
		return domain.ErrInsufficientStock
	}
	return s.cart.Set(ctx, userID, productID, qty)
}

func (s *CartService) RemoveItem(ctx context.Context, userID, productID int64) error {
	return s.cart.Remove(ctx, userID, productID)
}
