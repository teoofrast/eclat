package usecase

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"time"

	"eclat/internal/domain"
)

const (
	defaultPageSize = 24
	maxPageSize     = 100
)

type ProductInput struct {
	Name           string
	Description    string
	PriceMinor     int64
	SalePriceMinor int64 // 0 — без скидки
	Stock          int
	Active         bool
	CategoryID     *int64 // nil — без категории
	Label          string // пустой — без лейбла
	LabelColor     string
}

type ProductService struct {
	products ProductRepository
	images   ImageStorage
}

func NewProductService(products ProductRepository, images ImageStorage) *ProductService {
	return &ProductService{products: products, images: images}
}

func (s *ProductService) Create(ctx context.Context, in ProductInput) (*domain.Product, error) {
	now := time.Now()
	p := &domain.Product{
		PublicID:       newPublicID(),
		Name:           in.Name,
		Description:    in.Description,
		PriceMinor:     in.PriceMinor,
		SalePriceMinor: in.SalePriceMinor,
		Stock:          in.Stock,
		Active:         in.Active,
		CategoryID:     in.CategoryID,
		Label:          in.Label,
		LabelColor:     in.LabelColor,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := p.Validate(); err != nil {
		return nil, err
	}
	if err := s.products.Create(ctx, p); err != nil {
		return nil, err
	}
	return p, nil
}

func (s *ProductService) Update(ctx context.Context, id int64, in ProductInput) (*domain.Product, error) {
	p, err := s.products.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	p.Name = in.Name
	p.Description = in.Description
	p.PriceMinor = in.PriceMinor
	p.SalePriceMinor = in.SalePriceMinor
	p.Stock = in.Stock
	p.Active = in.Active
	p.CategoryID = in.CategoryID
	p.Label = in.Label
	p.LabelColor = in.LabelColor
	p.UpdatedAt = time.Now()
	if err := p.Validate(); err != nil {
		return nil, err
	}
	if err := s.products.Update(ctx, p); err != nil {
		return nil, err
	}
	return p, nil
}

// ResolveID переводит публичный идентификатор из адреса в числовой id.
func (s *ProductService) ResolveID(ctx context.Context, publicID string) (int64, error) {
	return s.products.IDByPublicID(ctx, publicID)
}

// newPublicID возвращает 16 случайных hex-символов (64 бита): не угадать и не перебрать.
func newPublicID() string {
	raw := make([]byte, 8)
	rand.Read(raw) // crypto/rand.Read не возвращает ошибку
	return hex.EncodeToString(raw)
}

// Trash удаляет товар мягко: он пропадает из каталога, но остаётся в админке.
func (s *ProductService) Trash(ctx context.Context, id int64) error {
	now := time.Now()
	return s.products.SetDeleted(ctx, id, &now)
}

// Restore возвращает мягко удалённый товар.
func (s *ProductService) Restore(ctx context.Context, id int64) error {
	return s.products.SetDeleted(ctx, id, nil)
}

// Delete стирает товар и все его фото безвозвратно.
func (s *ProductService) Delete(ctx context.Context, id int64) error {
	p, err := s.products.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if err := s.products.Delete(ctx, id); err != nil {
		return err
	}
	var firstErr error
	for _, img := range p.Images {
		if err := s.images.Delete(ctx, img.URL); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// Get возвращает товар; скрытые и удалённые видны только при includeInactive (админке).
func (s *ProductService) Get(ctx context.Context, id int64, includeInactive bool) (*domain.Product, error) {
	p, err := s.products.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if !p.Visible() && !includeInactive {
		return nil, domain.ErrNotFound
	}
	return p, nil
}

func (s *ProductService) List(ctx context.Context, f ProductFilter) ([]domain.Product, int, error) {
	if f.Limit <= 0 {
		f.Limit = defaultPageSize
	}
	if f.Limit > maxPageSize {
		f.Limit = maxPageSize
	}
	if f.Offset < 0 {
		f.Offset = 0
	}
	return s.products.List(ctx, f)
}

// AddImage добавляет товару фото. Первое фото становится главным.
func (s *ProductService) AddImage(ctx context.Context, id int64, r io.Reader) (*domain.Product, error) {
	p, err := s.products.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if len(p.Images) >= domain.MaxProductImages {
		return nil, domain.Invalid("У товара уже максимум фото. Удалите лишнее, чтобы добавить новое")
	}
	url, err := s.images.Save(ctx, r)
	if err != nil {
		return nil, err
	}
	if err := s.products.AddImage(ctx, id, url); err != nil {
		_ = s.images.Delete(ctx, url)
		return nil, err
	}
	return s.products.GetByID(ctx, id)
}

// RemoveImage удаляет фото товара; главным становится следующее по порядку.
func (s *ProductService) RemoveImage(ctx context.Context, id, imageID int64) (*domain.Product, error) {
	url, err := s.products.RemoveImage(ctx, id, imageID)
	if err != nil {
		return nil, err
	}
	// Запись уже удалена; осиротевший файл не повод отвечать ошибкой.
	_ = s.images.Delete(ctx, url)
	return s.products.GetByID(ctx, id)
}

// SetMainImage делает фото главным: оно показывается в каталоге и первым в галерее.
func (s *ProductService) SetMainImage(ctx context.Context, id, imageID int64) (*domain.Product, error) {
	if err := s.products.SetMainImage(ctx, id, imageID); err != nil {
		return nil, err
	}
	return s.products.GetByID(ctx, id)
}
