package httpapi

import (
	"net/http"
	"time"

	"eclat/internal/domain"
	"eclat/internal/usecase"
)

// --- Корзина ---

type cartItemDTO struct {
	Product  productDTO `json:"product"`
	Quantity int        `json:"quantity"`
}

type cartDTO struct {
	Items      []cartItemDTO `json:"items"`
	TotalMinor int64         `json:"totalMinor"`
}

func (s *Server) getCart(w http.ResponseWriter, r *http.Request, u *domain.User) {
	s.writeCart(w, r, u)
}

func (s *Server) writeCart(w http.ResponseWriter, r *http.Request, u *domain.User) {
	items, err := s.cart.Items(r.Context(), u.ID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	out := cartDTO{Items: make([]cartItemDTO, len(items))}
	for i := range items {
		out.Items[i] = cartItemDTO{Product: toProductDTO(&items[i].Product), Quantity: items[i].Quantity}
		out.TotalMinor += items[i].Product.FinalPriceMinor() * int64(items[i].Quantity)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) setCartItem(w http.ResponseWriter, r *http.Request, u *domain.User) {
	productID, err := s.productID(r, "productID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	var in struct {
		Quantity int `json:"quantity"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	if err := s.cart.SetItem(r.Context(), u.ID, productID, in.Quantity); err != nil {
		writeError(w, r, err)
		return
	}
	s.writeCart(w, r, u)
}

func (s *Server) removeCartItem(w http.ResponseWriter, r *http.Request, u *domain.User) {
	productID, err := s.productID(r, "productID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := s.cart.RemoveItem(r.Context(), u.ID, productID); err != nil {
		writeError(w, r, err)
		return
	}
	s.writeCart(w, r, u)
}

// --- Заказы ---

type orderItemDTO struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	PriceMinor int64  `json:"priceMinor"`
	Quantity   int    `json:"quantity"`
}

type orderDTO struct {
	ID     int64  `json:"id"`
	UserID int64  `json:"userId"`
	Status string `json:"status"`
	// Editable — покупатель ещё может изменить или отменить заказ.
	Editable     bool           `json:"editable"`
	TotalMinor   int64          `json:"totalMinor"`
	CustomerName string         `json:"customerName"`
	Phone        string         `json:"phone"`
	Address      string         `json:"address"`
	Items        []orderItemDTO `json:"items"`
	CreatedAt    time.Time      `json:"createdAt"`
}

func toOrderDTO(o *domain.Order) orderDTO {
	out := orderDTO{
		ID:           o.ID,
		UserID:       o.UserID,
		Status:       string(o.Status),
		Editable:     o.Editable(),
		TotalMinor:   o.TotalMinor,
		CustomerName: o.CustomerName,
		Phone:        o.Phone,
		Address:      o.Address,
		Items:        make([]orderItemDTO, len(o.Items)),
		CreatedAt:    o.CreatedAt,
	}
	for i, it := range o.Items {
		out.Items[i] = orderItemDTO{ID: it.ID, Name: it.Name, PriceMinor: it.PriceMinor, Quantity: it.Quantity}
	}
	return out
}

func toOrderDTOs(orders []domain.Order) []orderDTO {
	out := make([]orderDTO, len(orders))
	for i := range orders {
		out[i] = toOrderDTO(&orders[i])
	}
	return out
}

func (s *Server) checkout(w http.ResponseWriter, r *http.Request, u *domain.User) {
	if !s.ordersByIP.allow(clientIP(r)) {
		tooManyRequests(w)
		return
	}
	var in struct {
		CustomerName string `json:"customerName"`
		Phone        string `json:"phone"`
		Address      string `json:"address"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	// Статус, цены и сумму клиент передать не может: в теле только контакты,
	// лишние поля отклоняются (DisallowUnknownFields).
	o, replayed, err := s.orders.Checkout(r.Context(), u.ID, r.Header.Get("Idempotency-Key"), usecase.CheckoutInput{
		CustomerName: in.CustomerName,
		Phone:        in.Phone,
		Address:      in.Address,
		ClientIP:     clientIP(r),
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	status := http.StatusCreated
	if replayed {
		status = http.StatusOK
	}
	writeJSON(w, status, toOrderDTO(o))
}

func (s *Server) listMyOrders(w http.ResponseWriter, r *http.Request, u *domain.User) {
	orders, err := s.orders.ListMine(r.Context(), u.ID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toOrderDTOs(orders))
}

func (s *Server) getOrder(w http.ResponseWriter, r *http.Request, u *domain.User) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, r, err)
		return
	}
	o, err := s.orders.Get(r.Context(), u, id)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toOrderDTO(o))
}

// updateOrder — правка своего заказа покупателем: контакты и количество в позициях.
// Цены, сумму и статус передать нельзя: лишние поля отклоняются.
func (s *Server) updateOrder(w http.ResponseWriter, r *http.Request, u *domain.User) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, r, err)
		return
	}
	var in struct {
		CustomerName string `json:"customerName"`
		Phone        string `json:"phone"`
		Address      string `json:"address"`
		Items        []struct {
			ID       int64 `json:"id"`
			Quantity int   `json:"quantity"`
		} `json:"items"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	update := usecase.OrderUpdate{
		CheckoutInput: usecase.CheckoutInput{CustomerName: in.CustomerName, Phone: in.Phone, Address: in.Address},
		Quantities:    make(map[int64]int, len(in.Items)),
	}
	for _, it := range in.Items {
		update.Quantities[it.ID] = it.Quantity
	}
	o, err := s.orders.Update(r.Context(), u.ID, id, update)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toOrderDTO(o))
}

func (s *Server) cancelOrder(w http.ResponseWriter, r *http.Request, u *domain.User) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, r, err)
		return
	}
	o, err := s.orders.Cancel(r.Context(), u.ID, id)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toOrderDTO(o))
}

func (s *Server) adminListOrders(w http.ResponseWriter, r *http.Request, _ *domain.User) {
	orders, err := s.orders.ListAll(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toOrderDTOs(orders))
}

// deleteOrder стирает заказ безвозвратно; бронь нового заказа возвращается на склад.
func (s *Server) deleteOrder(w http.ResponseWriter, r *http.Request, _ *domain.User) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := s.orders.Delete(r.Context(), id); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) setOrderStatus(w http.ResponseWriter, r *http.Request, _ *domain.User) {
	id, err := pathID(r, "id")
	if err != nil {
		writeError(w, r, err)
		return
	}
	var in struct {
		Status string `json:"status"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	o, err := s.orders.SetStatus(r.Context(), id, domain.OrderStatus(in.Status))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toOrderDTO(o))
}
