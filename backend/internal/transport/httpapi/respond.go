package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"eclat/internal/domain"
)

const maxJSONBody = 1 << 20

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("write response", "err", err)
	}
}

func writeErrorBody(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]errorBody{"error": {Code: code, Message: msg}})
}

// writeError переводит ошибки домена в HTTP-ответы. Всё неизвестное — 500
// без подробностей наружу, подробности уходят в лог.
func writeError(w http.ResponseWriter, r *http.Request, err error) {
	var (
		invalid  *domain.ValidationError
		tooLarge *http.MaxBytesError
	)
	switch {
	case errors.As(err, &invalid):
		writeErrorBody(w, http.StatusBadRequest, "validation", invalid.Msg)
	case errors.As(err, &tooLarge):
		writeErrorBody(w, http.StatusRequestEntityTooLarge, "too_large", "Слишком большой запрос")
	case errors.Is(err, domain.ErrEmptyCart):
		writeErrorBody(w, http.StatusBadRequest, "empty_cart", "Корзина пуста")
	case errors.Is(err, domain.ErrInvalidCredentials):
		writeErrorBody(w, http.StatusUnauthorized, "invalid_credentials", "Неверный email или пароль")
	case errors.Is(err, domain.ErrUnauthorized):
		writeErrorBody(w, http.StatusUnauthorized, "unauthorized", "Требуется вход")
	case errors.Is(err, domain.ErrForbidden):
		writeErrorBody(w, http.StatusForbidden, "forbidden", "Недостаточно прав")
	case errors.Is(err, domain.ErrNotFound):
		writeErrorBody(w, http.StatusNotFound, "not_found", "Не найдено")
	case errors.Is(err, domain.ErrEmailTaken):
		writeErrorBody(w, http.StatusConflict, "email_taken", "Этот email уже зарегистрирован")
	case errors.Is(err, domain.ErrTooManyOrders):
		writeErrorBody(w, http.StatusTooManyRequests, "too_many_orders", "У вас уже есть неоплаченные заказы. Оплатите или отмените их, чтобы оформить новый")
	case errors.Is(err, domain.ErrInsufficientStock):
		writeErrorBody(w, http.StatusConflict, "insufficient_stock", "Недостаточно товара на складе")
	default:
		slog.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
		writeErrorBody(w, http.StatusInternalServerError, "internal", "Внутренняя ошибка сервера")
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBody)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return err
		}
		return domain.Invalid("Некорректное тело запроса")
	}
	return nil
}

func pathID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || id <= 0 {
		return 0, domain.ErrNotFound
	}
	return id, nil
}
