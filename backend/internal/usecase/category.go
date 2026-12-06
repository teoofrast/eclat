package usecase

import (
	"context"
	"time"

	"eclat/internal/domain"
)

type CategoryService struct {
	categories CategoryRepository
}

func NewCategoryService(categories CategoryRepository) *CategoryService {
	return &CategoryService{categories: categories}
}

// List возвращает все категории по алфавиту.
func (s *CategoryService) List(ctx context.Context) ([]domain.Category, error) {
	return s.categories.List(ctx)
}

func (s *CategoryService) Create(ctx context.Context, name string) (*domain.Category, error) {
	c := &domain.Category{Name: name, CreatedAt: time.Now()}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	if err := s.categories.Create(ctx, c); err != nil {
		return nil, err
	}
	return c, nil
}

func (s *CategoryService) Rename(ctx context.Context, id int64, name string) (*domain.Category, error) {
	c := &domain.Category{ID: id, Name: name}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	if err := s.categories.Rename(ctx, c); err != nil {
		return nil, err
	}
	return c, nil
}

// Delete удаляет категорию; её товары остаются в каталоге без категории.
func (s *CategoryService) Delete(ctx context.Context, id int64) error {
	return s.categories.Delete(ctx, id)
}
