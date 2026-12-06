package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"eclat/internal/domain"
	"eclat/internal/usecase"
)

const maxImageBytes = 5 << 20

type productDTO struct {
	// ID — публичный идентификатор; числовой id из базы наружу не отдаётся.
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	PriceMinor  int64  `json:"priceMinor"`
	// SalePriceMinor — цена со скидкой; 0 — скидки нет.
	SalePriceMinor int64  `json:"salePriceMinor"`
	Stock          int    `json:"stock"`
	ImageURL       string `json:"imageUrl"`
	Active         bool   `json:"active"`
	// CategoryID — категория товара; null — без категории.
	CategoryID *int64 `json:"categoryId"`
	// Label — цветной лейбл на карточке; пустой — лейбла нет. LabelColor — имя цвета.
	Label      string `json:"label"`
	LabelColor string `json:"labelColor"`
	// DeletedAt не nil у мягко удалённых товаров; покупателям такие не отдаются.
	DeletedAt *time.Time `json:"deletedAt"`
	CreatedAt time.Time  `json:"createdAt"`
}

func toProductDTO(p *domain.Product) productDTO {
	return productDTO{
		ID:             p.PublicID,
		Name:           p.Name,
		Description:    p.Description,
		PriceMinor:     p.PriceMinor,
		SalePriceMinor: p.SalePriceMinor,
		Stock:          p.Stock,
		ImageURL:       p.ImageURL,
		Active:         p.Active,
		CategoryID:     p.CategoryID,
		Label:          p.Label,
		LabelColor:     p.LabelColor,
		DeletedAt:      p.DeletedAt,
		CreatedAt:      p.CreatedAt,
	}
}

type productImageDTO struct {
	ID  int64  `json:"id"`
	URL string `json:"url"`
}

// productDetailDTO — товар со всеми фото: так он отдаётся по одному
// (страница товара, форма в админке). В списках и корзине — только главное фото.
type productDetailDTO struct {
	productDTO
	Images []productImageDTO `json:"images"`
}

func toProductDetailDTO(p *domain.Product) productDetailDTO {
	out := productDetailDTO{productDTO: toProductDTO(p), Images: make([]productImageDTO, len(p.Images))}
	for i, img := range p.Images {
		out.Images[i] = productImageDTO{ID: img.ID, URL: img.URL}
	}
	return out
}

// productID читает публичный идентификатор товара из пути и находит по нему числовой id.
func (s *Server) productID(r *http.Request, name string) (int64, error) {
	publicID := r.PathValue(name)
	if publicID == "" {
		return 0, domain.ErrNotFound
	}
	return s.products.ResolveID(r.Context(), publicID)
}

type productInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	PriceMinor  int64  `json:"priceMinor"`
	// SalePriceMinor — цена со скидкой; 0 — скидки нет.
	SalePriceMinor int64 `json:"salePriceMinor"`
	Stock          int   `json:"stock"`
	Active         bool  `json:"active"`
	// CategoryID — категория товара; null или отсутствует — без категории.
	CategoryID *int64 `json:"categoryId"`
	// Label — текст лейбла, пустой — без лейбла; LabelColor — green, gold, red или dark.
	Label      string `json:"label"`
	LabelColor string `json:"labelColor"`
}

func (in productInput) toUsecase() usecase.ProductInput {
	return usecase.ProductInput{
		Name:           in.Name,
		Description:    in.Description,
		PriceMinor:     in.PriceMinor,
		SalePriceMinor: in.SalePriceMinor,
		Stock:          in.Stock,
		Active:         in.Active,
		CategoryID:     in.CategoryID,
		Label:          in.Label,
		LabelColor:     in.LabelColor,
	}
}

// adminProductDTO — товар для админки: к обычным полям добавлена бронь.
type adminProductDTO struct {
	productDTO
	// Reserved — сколько штук лежит в неоплаченных заказах (уже списано с остатка).
	Reserved int `json:"reserved"`
}

type productPage struct {
	Items []productDTO `json:"items"`
	Total int          `json:"total"`
}

func (s *Server) listProducts(w http.ResponseWriter, r *http.Request) {
	s.writeProductList(w, r, true)
}

func (s *Server) adminListProducts(w http.ResponseWriter, r *http.Request, _ *domain.User) {
	s.writeProductList(w, r, false)
}

// writeProductList отдаёт страницу каталога; в админской версии (onlyActive == false)
// видны скрытые и удалённые товары и у каждого указана бронь.
func (s *Server) writeProductList(w http.ResponseWriter, r *http.Request, onlyActive bool) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	// Нечисловая категория не совпадает ни с одной: каталог окажется пустым.
	categoryID := int64(0)
	if raw := q.Get("category"); raw != "" {
		if categoryID, _ = strconv.ParseInt(raw, 10, 64); categoryID <= 0 {
			categoryID = -1
		}
	}
	items, total, err := s.products.List(r.Context(), usecase.ProductFilter{
		Query:      q.Get("q"),
		OnlyActive: onlyActive,
		CategoryID: categoryID,
		Limit:      limit,
		Offset:     offset,
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	if onlyActive {
		page := productPage{Items: make([]productDTO, len(items)), Total: total}
		for i := range items {
			page.Items[i] = toProductDTO(&items[i])
		}
		writeJSON(w, http.StatusOK, page)
		return
	}
	reserved, err := s.orders.ReservedQuantities(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	adminItems := make([]adminProductDTO, len(items))
	for i := range items {
		adminItems[i] = adminProductDTO{productDTO: toProductDTO(&items[i]), Reserved: reserved[items[i].ID]}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": adminItems, "total": total})
}

func (s *Server) getProduct(w http.ResponseWriter, r *http.Request) {
	s.writeProduct(w, r, false)
}

func (s *Server) adminGetProduct(w http.ResponseWriter, r *http.Request, _ *domain.User) {
	s.writeProduct(w, r, true)
}

func (s *Server) writeProduct(w http.ResponseWriter, r *http.Request, includeInactive bool) {
	id, err := s.productID(r, "id")
	if err != nil {
		writeError(w, r, err)
		return
	}
	p, err := s.products.Get(r.Context(), id, includeInactive)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toProductDetailDTO(p))
}

func (s *Server) createProduct(w http.ResponseWriter, r *http.Request, _ *domain.User) {
	var in productInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	p, err := s.products.Create(r.Context(), in.toUsecase())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toProductDTO(p))
}

func (s *Server) updateProduct(w http.ResponseWriter, r *http.Request, _ *domain.User) {
	id, err := s.productID(r, "id")
	if err != nil {
		writeError(w, r, err)
		return
	}
	var in productInput
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	p, err := s.products.Update(r.Context(), id, in.toUsecase())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toProductDetailDTO(p))
}

// trashProduct удаляет мягко: товар скрывается и может быть восстановлен.
func (s *Server) trashProduct(w http.ResponseWriter, r *http.Request, _ *domain.User) {
	s.productAction(w, r, s.products.Trash)
}

func (s *Server) restoreProduct(w http.ResponseWriter, r *http.Request, _ *domain.User) {
	s.productAction(w, r, s.products.Restore)
}

// deleteProductPermanently стирает товар и его фото безвозвратно.
func (s *Server) deleteProductPermanently(w http.ResponseWriter, r *http.Request, _ *domain.User) {
	s.productAction(w, r, s.products.Delete)
}

func (s *Server) productAction(w http.ResponseWriter, r *http.Request, action func(ctx context.Context, id int64) error) {
	id, err := s.productID(r, "id")
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := action(r.Context(), id); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// uploadProductImage принимает multipart-форму с полем "image" и добавляет фото товару.
func (s *Server) uploadProductImage(w http.ResponseWriter, r *http.Request, _ *domain.User) {
	id, err := s.productID(r, "id")
	if err != nil {
		writeError(w, r, err)
		return
	}
	// Небольшой запас сверх лимита — на служебные части multipart.
	r.Body = http.MaxBytesReader(w, r.Body, maxImageBytes+4096)
	file, _, err := r.FormFile("image")
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeErrorBody(w, http.StatusRequestEntityTooLarge, "too_large", "Файл больше 5 МБ")
			return
		}
		writeError(w, r, domain.Invalid("Приложите файл в поле image"))
		return
	}
	defer file.Close()
	defer r.MultipartForm.RemoveAll()

	p, err := s.products.AddImage(r.Context(), id, file)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toProductDetailDTO(p))
}

func (s *Server) deleteProductImage(w http.ResponseWriter, r *http.Request, _ *domain.User) {
	s.productImageAction(w, r, s.products.RemoveImage)
}

// setMainProductImage делает фото главным: оно показывается в каталоге.
func (s *Server) setMainProductImage(w http.ResponseWriter, r *http.Request, _ *domain.User) {
	s.productImageAction(w, r, s.products.SetMainImage)
}

func (s *Server) productImageAction(w http.ResponseWriter, r *http.Request,
	action func(ctx context.Context, id, imageID int64) (*domain.Product, error)) {
	id, err := s.productID(r, "id")
	if err != nil {
		writeError(w, r, err)
		return
	}
	imageID, err := pathID(r, "imageID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	p, err := action(r.Context(), id, imageID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toProductDetailDTO(p))
}
