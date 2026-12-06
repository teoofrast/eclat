package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestAPIRateLimit(t *testing.T) {
	s := New(Options{APIRate: 2, APIBurst: 5})
	h := s.limitAPI(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	get := func(path, ip string) int {
		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set("X-Forwarded-For", ip)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}

	// Запас в 5 запросов проходит разом, шестой отклоняется.
	for i := range 5 {
		if got := get("/api/products", "1.1.1.1"); got != 200 {
			t.Fatalf("запрос %d: status %d, want 200", i+1, got)
		}
	}
	if got := get("/api/products", "1.1.1.1"); got != 429 {
		t.Fatalf("сверх лимита: status %d, want 429", got)
	}
	// Другой адрес и картинки лимит не задевает.
	if got := get("/api/products", "2.2.2.2"); got != 200 {
		t.Fatalf("другой адрес: status %d, want 200", got)
	}
	if got := get("/uploads/a.jpg", "1.1.1.1"); got != 200 {
		t.Fatalf("картинка: status %d, want 200", got)
	}
	// Через секунду накапливается два запроса — не больше.
	time.Sleep(1100 * time.Millisecond)
	if a, b, c := get("/api/products", "1.1.1.1"), get("/api/products", "1.1.1.1"), get("/api/products", "1.1.1.1"); a != 200 || b != 200 || c != 429 {
		t.Fatalf("через секунду: %d %d %d, want 200 200 429", a, b, c)
	}
}
