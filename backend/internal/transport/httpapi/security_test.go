package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	pngenc "image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"eclat/internal/repository/sqlite"
	"eclat/internal/security"
	"eclat/internal/storage"
	"eclat/internal/transport/httpapi"
	"eclat/internal/usecase"
)

const (
	adminEmail    = "admin@test.local"
	adminPassword = "admin-password"
)

type client struct {
	t    *testing.T
	base string
	http *http.Client
}

func newClient(t *testing.T, base string) *client {
	jar, _ := cookiejar.New(nil)
	return &client{t: t, base: base, http: &http.Client{Jar: jar}}
}

// do отправляет запрос и возвращает статус и разобранное JSON-тело (если оно есть).
func (c *client) do(method, path, body string, headers ...string) (int, map[string]any) {
	c.t.Helper()
	req, err := http.NewRequest(method, c.base+path, strings.NewReader(body))
	if err != nil {
		c.t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return res.StatusCode, out
}

func (c *client) mustDo(want int, method, path, body string, headers ...string) map[string]any {
	c.t.Helper()
	got, out := c.do(method, path, body, headers...)
	if got != want {
		c.t.Fatalf("%s %s: status %d, want %d (body %v)", method, path, got, want, out)
	}
	return out
}

func startServer(t *testing.T) string {
	t.Helper()
	ctx := context.Background()
	dir := t.TempDir()
	db, err := sqlite.Open(ctx, filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	images, err := storage.NewLocal(filepath.Join(dir, "uploads"))
	if err != nil {
		t.Fatal(err)
	}
	products := sqlite.NewProductRepo(db)
	cart := sqlite.NewCartRepo(db)
	auth := usecase.NewAuthService(sqlite.NewUserRepo(db), sqlite.NewSessionRepo(db), security.BcryptHasher{}, time.Hour)
	if _, err := auth.EnsureAdmin(ctx, adminEmail, adminPassword); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(httpapi.New(httpapi.Options{
		Auth:       auth,
		Products:   usecase.NewProductService(products, images),
		Categories: usecase.NewCategoryService(sqlite.NewCategoryRepo(db)),
		Cart:       usecase.NewCartService(cart, products),
		Orders:     usecase.NewOrderService(sqlite.NewOrderRepo(db), cart, products, db),
		UploadDir:  images.Dir(),
	}).Handler())
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestSecurity(t *testing.T) {
	base := startServer(t)
	guest := newClient(t, base)
	admin := newClient(t, base)
	buyer := newClient(t, base)
	other := newClient(t, base)

	admin.mustDo(200, "POST", "/api/auth/login", `{"email":"`+adminEmail+`","password":"`+adminPassword+`"}`)
	buyer.mustDo(201, "POST", "/api/auth/register", `{"email":"buyer@test.local","password":"buyer-password"}`)
	other.mustDo(201, "POST", "/api/auth/register", `{"email":"other@test.local","password":"other-password"}`)
	pid := admin.mustDo(201, "POST", "/api/admin/products", `{"name":"Чай","description":"","priceMinor":150000,"stock":5,"active":true}`)["id"].(string)

	t.Run("нельзя назначить себе роль при регистрации", func(t *testing.T) {
		guest.mustDo(400, "POST", "/api/auth/register", `{"email":"evil@test.local","password":"evil-password","role":"admin"}`)
	})

	t.Run("закрытые эндпоинты: без сессии 401, админка для не-админов выглядит как 404", func(t *testing.T) {
		// Корзина и список заказов без сессии просто пусты; гостевой сценарий — в TestGuestCheckout.
		userRoutes := [][2]string{
			{"GET", "/api/auth/me"},
			{"DELETE", "/api/cart/items/1"},
			{"POST", "/api/orders"},
			{"GET", "/api/orders/1"},
			{"PATCH", "/api/orders/1"},
			{"POST", "/api/orders/1/cancel"},
		}
		adminRoutes := [][2]string{
			{"GET", "/api/admin/products"},
			{"GET", "/api/admin/products/1"},
			{"POST", "/api/admin/products"},
			{"PUT", "/api/admin/products/1"},
			{"DELETE", "/api/admin/products/1"},
			{"POST", "/api/admin/products/1/restore"},
			{"DELETE", "/api/admin/products/1/permanent"},
			{"POST", "/api/admin/products/1/images"},
			{"DELETE", "/api/admin/products/1/images/1"},
			{"POST", "/api/admin/products/1/images/1/main"},
			{"POST", "/api/admin/categories"},
			{"PUT", "/api/admin/categories/1"},
			{"DELETE", "/api/admin/categories/1"},
			{"GET", "/api/admin/orders"},
			{"PATCH", "/api/admin/orders/1"},
			{"DELETE", "/api/admin/orders/1"},
		}
		for _, r := range userRoutes {
			if got, _ := guest.do(r[0], r[1], `{}`); got != 401 {
				t.Errorf("guest %s %s: status %d, want 401", r[0], r[1], got)
			}
		}
		// Админка отвечает так же, как несуществующий адрес.
		_, missing := guest.do("GET", "/api/no-such-page", "")
		for _, r := range adminRoutes {
			for who, c := range map[string]*client{"guest": guest, "customer": buyer} {
				got, body := c.do(r[0], r[1], `{}`)
				if got != 404 || !reflect.DeepEqual(body, missing) {
					t.Errorf("%s %s %s: status %d body %v, want 404 как у несуществующего адреса", who, r[0], r[1], got, body)
				}
			}
		}
	})

	t.Run("SQL-инъекция не проходит", func(t *testing.T) {
		for _, payload := range []string{`' OR '1'='1`, `%' OR 1=1 --`, `'; DROP TABLE products; --`} {
			out := guest.mustDo(200, "GET", "/api/products?q="+url.QueryEscape(payload), "")
			if out["total"].(float64) != 0 {
				t.Errorf("q=%q matched products: %v", payload, out)
			}
		}
		if got, _ := guest.do("POST", "/api/auth/login", `{"email":"' OR '1'='1' --","password":"' OR '1'='1"}`); got != 401 {
			t.Errorf("injection login: status %d, want 401", got)
		}
		if got, _ := guest.do("GET", "/api/products/1%20OR%201=1", ""); got != 404 {
			t.Errorf("injection in id: status %d, want 404", got)
		}
		// Таблица цела и товар на месте.
		if out := guest.mustDo(200, "GET", "/api/products", ""); out["total"].(float64) != 1 {
			t.Errorf("products after injection attempts: %v", out)
		}
	})

	const key = "key-0123456789abcdef"
	checkoutBody := `{"customerName":"Иван","phone":"+7 700 000 00 00","address":"Алматы"}`
	buyer.mustDo(200, "PUT", "/api/cart/items/"+pid, `{"quantity":2}`)

	t.Run("клиент не может подменить статус или сумму заказа", func(t *testing.T) {
		buyer.mustDo(400, "POST", "/api/orders",
			`{"customerName":"Иван","phone":"1","address":"Алматы","status":"paid","totalMinor":1}`, "Idempotency-Key", key)
		buyer.mustDo(400, "PUT", "/api/cart/items/"+pid, `{"quantity":2,"priceMinor":1}`)
		buyer.mustDo(400, "PUT", "/api/cart/items/"+pid, `{"quantity":-5}`)
	})

	var orderID string
	t.Run("оформление идемпотентно", func(t *testing.T) {
		buyer.mustDo(400, "POST", "/api/orders", checkoutBody) // без ключа нельзя
		first := buyer.mustDo(201, "POST", "/api/orders", checkoutBody, "Idempotency-Key", key)
		second := buyer.mustDo(200, "POST", "/api/orders", checkoutBody, "Idempotency-Key", key)
		if first["id"] != second["id"] {
			t.Fatalf("replay created another order: %v vs %v", first["id"], second["id"])
		}
		if first["status"] != "new" || first["totalMinor"].(float64) != 300000 {
			t.Fatalf("order = %v", first)
		}
		if p := guest.mustDo(200, "GET", "/api/products/"+pid, ""); p["stock"].(float64) != 3 {
			t.Fatalf("stock = %v, want 3 (списано один раз)", p["stock"])
		}
		orderID = "1"
	})

	t.Run("покупатель не может отметить заказ оплаченным", func(t *testing.T) {
		for _, method := range []string{"PATCH", "PUT", "POST"} {
			if got, _ := buyer.do(method, "/api/orders/"+orderID, `{"status":"paid"}`); got == 200 || got == 201 {
				t.Errorf("%s /api/orders/%s by customer: status %d", method, orderID, got)
			}
		}
		buyer.mustDo(404, "PATCH", "/api/admin/orders/"+orderID, `{"status":"paid"}`)
		if o := buyer.mustDo(200, "GET", "/api/orders/"+orderID, ""); o["status"] != "new" {
			t.Fatalf("status = %v, want new", o["status"])
		}
	})

	t.Run("чужой заказ недоступен", func(t *testing.T) {
		other.mustDo(404, "GET", "/api/orders/"+orderID, "")
		// Чужой ключ идемпотентности не раскрывает чужой заказ.
		other.mustDo(400, "POST", "/api/orders", checkoutBody, "Idempotency-Key", key)
	})

	t.Run("отмена идемпотентна: остаток возвращается один раз", func(t *testing.T) {
		admin.mustDo(200, "PATCH", "/api/admin/orders/"+orderID, `{"status":"cancelled"}`)
		admin.mustDo(200, "PATCH", "/api/admin/orders/"+orderID, `{"status":"cancelled"}`)
		if p := guest.mustDo(200, "GET", "/api/products/"+pid, ""); p["stock"].(float64) != 5 {
			t.Fatalf("stock = %v, want 5", p["stock"])
		}
	})

	t.Run("админ удаляет заказ навсегда; бронь нового заказа возвращается", func(t *testing.T) {
		// Отменённый заказ: остаток уже возвращён, второй раз не прибавляется.
		buyer.mustDo(404, "DELETE", "/api/admin/orders/"+orderID, "")
		admin.mustDo(204, "DELETE", "/api/admin/orders/"+orderID, "")
		admin.mustDo(404, "DELETE", "/api/admin/orders/"+orderID, "")
		buyer.mustDo(404, "GET", "/api/orders/"+orderID, "")
		if p := guest.mustDo(200, "GET", "/api/products/"+pid, ""); p["stock"].(float64) != 5 {
			t.Fatalf("stock = %v, want 5", p["stock"])
		}
		// Новый заказ держит бронь: при удалении она возвращается на склад.
		buyer.mustDo(200, "PUT", "/api/cart/items/"+pid, `{"quantity":2}`)
		fresh := buyer.mustDo(201, "POST", "/api/orders", checkoutBody, "Idempotency-Key", "key-delete-new-000001")
		admin.mustDo(204, "DELETE", "/api/admin/orders/"+fmt.Sprint(fresh["id"]), "")
		if p := guest.mustDo(200, "GET", "/api/products/"+pid, ""); p["stock"].(float64) != 5 {
			t.Fatalf("stock = %v, want 5", p["stock"])
		}
		// Оплаченный заказ: товар ушёл покупателю, остаток не меняется.
		buyer.mustDo(200, "PUT", "/api/cart/items/"+pid, `{"quantity":1}`)
		paid := fmt.Sprint(buyer.mustDo(201, "POST", "/api/orders", checkoutBody, "Idempotency-Key", "key-delete-paid-00001")["id"])
		admin.mustDo(200, "PATCH", "/api/admin/orders/"+paid, `{"status":"paid"}`)
		admin.mustDo(204, "DELETE", "/api/admin/orders/"+paid, "")
		if p := guest.mustDo(200, "GET", "/api/products/"+pid, ""); p["stock"].(float64) != 4 {
			t.Fatalf("stock = %v, want 4", p["stock"])
		}
	})

	t.Run("запрос с чужого сайта отклоняется (CSRF)", func(t *testing.T) {
		buyer.mustDo(403, "PUT", "/api/cart/items/"+pid, `{"quantity":1}`,
			"Origin", "https://evil.example", "Sec-Fetch-Site", "cross-site")
	})

	t.Run("перебор пароля упирается в лимит", func(t *testing.T) {
		last := 0
		for i := 0; i < 12; i++ {
			last, _ = guest.do("POST", "/api/auth/login", `{"email":"buyer@test.local","password":"wrong-password"}`)
		}
		if last != 429 {
			t.Fatalf("status after 12 attempts = %d, want 429", last)
		}
	})
}

func TestProductSoftDelete(t *testing.T) {
	base := startServer(t)
	guest := newClient(t, base)
	admin := newClient(t, base)
	buyer := newClient(t, base)

	admin.mustDo(200, "POST", "/api/auth/login", `{"email":"`+adminEmail+`","password":"`+adminPassword+`"}`)
	buyer.mustDo(201, "POST", "/api/auth/register", `{"email":"buyer@test.local","password":"buyer-password"}`)
	pid := admin.mustDo(201, "POST", "/api/admin/products", `{"name":"Чай","description":"","priceMinor":150000,"stock":5,"active":true}`)["id"].(string)
	buyer.mustDo(200, "PUT", "/api/cart/items/"+pid, `{"quantity":1}`)

	// Мягкое удаление: покупатель товар не видит и не может заказать, админ видит с пометкой.
	admin.mustDo(204, "DELETE", "/api/admin/products/"+pid, "")
	guest.mustDo(404, "GET", "/api/products/"+pid, "")
	if out := guest.mustDo(200, "GET", "/api/products", ""); out["total"].(float64) != 0 {
		t.Fatalf("удалённый товар виден в каталоге: %v", out)
	}
	buyer.mustDo(404, "PUT", "/api/cart/items/"+pid, `{"quantity":2}`)
	buyer.mustDo(400, "POST", "/api/orders",
		`{"customerName":"Иван","phone":"+7 700 000 00 00","address":"Алматы"}`, "Idempotency-Key", "key-0123456789abcdef")
	if p := admin.mustDo(200, "GET", "/api/admin/products/"+pid, ""); p["deletedAt"] == nil {
		t.Fatalf("у админа нет пометки удаления: %v", p)
	}

	// Восстановление возвращает товар в каталог.
	admin.mustDo(204, "POST", "/api/admin/products/"+pid+"/restore", "")
	if p := guest.mustDo(200, "GET", "/api/products/"+pid, ""); p["deletedAt"] != nil {
		t.Fatalf("после восстановления осталась пометка: %v", p)
	}

	// Удаление навсегда стирает товар из базы.
	admin.mustDo(204, "DELETE", "/api/admin/products/"+pid+"/permanent", "")
	admin.mustDo(404, "GET", "/api/admin/products/"+pid, "")
	admin.mustDo(404, "POST", "/api/admin/products/"+pid+"/restore", "")
}

func TestProductSalePrice(t *testing.T) {
	base := startServer(t)
	admin := newClient(t, base)
	buyer := newClient(t, base)

	admin.mustDo(200, "POST", "/api/auth/login", `{"email":"`+adminEmail+`","password":"`+adminPassword+`"}`)
	buyer.mustDo(201, "POST", "/api/auth/register", `{"email":"buyer@test.local","password":"buyer-password"}`)

	// Скидка обязана быть меньше обычной цены.
	admin.mustDo(400, "POST", "/api/admin/products", `{"name":"Чай","description":"","priceMinor":150000,"salePriceMinor":150000,"stock":5,"active":true}`)
	admin.mustDo(400, "POST", "/api/admin/products", `{"name":"Чай","description":"","priceMinor":150000,"salePriceMinor":-1,"stock":5,"active":true}`)
	p := admin.mustDo(201, "POST", "/api/admin/products", `{"name":"Чай","description":"","priceMinor":150000,"salePriceMinor":100000,"stock":5,"active":true}`)
	if p["salePriceMinor"].(float64) != 100000 {
		t.Fatalf("product = %v", p)
	}
	pid := p["id"].(string)

	// Наружу уходит случайный идентификатор, по числовому id из базы товар не открыть.
	if len(pid) != 16 {
		t.Fatalf("id = %q, want 16 случайных символов", pid)
	}
	admin.mustDo(404, "GET", "/api/admin/products/1", "")
	buyer.mustDo(404, "GET", "/api/products/1", "")
	buyer.mustDo(404, "PUT", "/api/cart/items/1", `{"quantity":1}`)

	// Корзина и заказ считаются по цене со скидкой.
	if cart := buyer.mustDo(200, "PUT", "/api/cart/items/"+pid, `{"quantity":2}`); cart["totalMinor"].(float64) != 200000 {
		t.Fatalf("cart total = %v, want 200000", cart["totalMinor"])
	}
	order := buyer.mustDo(201, "POST", "/api/orders",
		`{"customerName":"Иван","phone":"+7 700 000 00 00","address":"Алматы"}`, "Idempotency-Key", "key-0123456789abcdef")
	if order["totalMinor"].(float64) != 200000 {
		t.Fatalf("order total = %v, want 200000", order["totalMinor"])
	}

	// Скидку можно снять: без поля salePriceMinor товар снова продаётся по обычной цене.
	admin.mustDo(200, "PUT", "/api/admin/products/"+pid, `{"name":"Чай","description":"","priceMinor":150000,"stock":3,"active":true}`)
	if cart := buyer.mustDo(200, "PUT", "/api/cart/items/"+pid, `{"quantity":1}`); cart["totalMinor"].(float64) != 150000 {
		t.Fatalf("cart total = %v, want 150000", cart["totalMinor"])
	}
}

func TestCustomerEditsOrder(t *testing.T) {
	base := startServer(t)
	admin := newClient(t, base)
	buyer := newClient(t, base)
	other := newClient(t, base)

	admin.mustDo(200, "POST", "/api/auth/login", `{"email":"`+adminEmail+`","password":"`+adminPassword+`"}`)
	buyer.mustDo(201, "POST", "/api/auth/register", `{"email":"buyer@test.local","password":"buyer-password"}`)
	other.mustDo(201, "POST", "/api/auth/register", `{"email":"other@test.local","password":"other-password"}`)
	tea := admin.mustDo(201, "POST", "/api/admin/products", `{"name":"Чай","description":"","priceMinor":150000,"stock":5,"active":true}`)["id"].(string)
	cup := admin.mustDo(201, "POST", "/api/admin/products", `{"name":"Чашка","description":"","priceMinor":400000,"stock":1,"active":true}`)["id"].(string)
	stock := func(pid string) float64 {
		t.Helper()
		return admin.mustDo(200, "GET", "/api/admin/products/"+pid, "")["stock"].(float64)
	}
	// reserved — бронь товара в списке админки.
	reserved := func(pid string) float64 {
		t.Helper()
		for _, p := range admin.mustDo(200, "GET", "/api/admin/products", "")["items"].([]any) {
			if p := p.(map[string]any); p["id"] == pid {
				return p["reserved"].(float64)
			}
		}
		t.Fatalf("товар %s не найден в списке админки", pid)
		return 0
	}
	checkout := func(key string) map[string]any {
		t.Helper()
		return buyer.mustDo(201, "POST", "/api/orders",
			`{"customerName":"Иван","phone":"+7 700 000 00 00","address":"Алматы"}`, "Idempotency-Key", key)
	}
	contacts := `"customerName":"Пётр","phone":"+7 701 111 11 11","address":"Астана"`

	buyer.mustDo(200, "PUT", "/api/cart/items/"+tea, `{"quantity":2}`)
	buyer.mustDo(200, "PUT", "/api/cart/items/"+cup, `{"quantity":1}`)
	order := checkout("key-0000000000000001")
	if order["editable"] != true {
		t.Fatalf("новый заказ должен быть редактируемым: %v", order)
	}
	items := order["items"].([]any)
	// Админ видит бронь по неоплаченным заказам; покупателю каталог её не показывает.
	if reserved(tea) != 2 || reserved(cup) != 1 {
		t.Fatalf("бронь: чай %v (ждём 2), чашка %v (ждём 1)", reserved(tea), reserved(cup))
	}
	if p := buyer.mustDo(200, "GET", "/api/products/"+tea, ""); p["reserved"] != nil {
		t.Fatalf("бронь видна покупателю: %v", p)
	}
	teaItem := fmt.Sprint(items[0].(map[string]any)["id"])
	cupItem := fmt.Sprint(items[1].(map[string]any)["id"])

	// Чужой заказ не изменить и не отменить; цену и статус подменить нельзя.
	other.mustDo(404, "PATCH", "/api/orders/1", `{`+contacts+`}`)
	other.mustDo(404, "POST", "/api/orders/1/cancel", "")
	buyer.mustDo(400, "PATCH", "/api/orders/1", `{`+contacts+`,"totalMinor":1}`)
	buyer.mustDo(400, "PATCH", "/api/orders/1", `{`+contacts+`,"items":[{"id":`+teaItem+`,"quantity":1,"priceMinor":1}]}`)
	buyer.mustDo(400, "PATCH", "/api/orders/1", `{`+contacts+`,"items":[{"id":999,"quantity":1}]}`)
	buyer.mustDo(400, "PATCH", "/api/orders/1", `{`+contacts+`,"items":[{"id":`+teaItem+`,"quantity":-1}]}`)
	// Больше, чем есть на складе (2 в заказе + 3 свободных), не взять.
	buyer.mustDo(409, "PATCH", "/api/orders/1", `{`+contacts+`,"items":[{"id":`+teaItem+`,"quantity":6}]}`)
	// Все позиции убрать нельзя — для этого есть отмена.
	buyer.mustDo(400, "PATCH", "/api/orders/1", `{`+contacts+`,"items":[{"id":`+teaItem+`,"quantity":0},{"id":`+cupItem+`,"quantity":0}]}`)
	if stock(tea) != 3 || stock(cup) != 0 {
		t.Fatalf("отклонённые правки изменили остатки: чай %v, чашка %v", stock(tea), stock(cup))
	}

	// Меняем контакты, чая берём 4, чашку убираем: сумма и остатки пересчитаны.
	order = buyer.mustDo(200, "PATCH", "/api/orders/1", `{`+contacts+`,"items":[{"id":`+teaItem+`,"quantity":4},{"id":`+cupItem+`,"quantity":0}]}`)
	if order["totalMinor"].(float64) != 600000 || order["customerName"] != "Пётр" || len(order["items"].([]any)) != 1 {
		t.Fatalf("order = %v", order)
	}
	if stock(tea) != 1 || stock(cup) != 1 {
		t.Fatalf("остатки: чай %v (ждём 1), чашка %v (ждём 1)", stock(tea), stock(cup))
	}

	// Цена в заказе зафиксирована: подорожавший товар не меняет сумму при правке.
	admin.mustDo(200, "PUT", "/api/admin/products/"+tea, `{"name":"Чай","description":"","priceMinor":999900,"stock":1,"active":true}`)
	if order = buyer.mustDo(200, "PATCH", "/api/orders/1", `{`+contacts+`,"items":[{"id":`+teaItem+`,"quantity":5}]}`); order["totalMinor"].(float64) != 750000 {
		t.Fatalf("total = %v, want 750000", order["totalMinor"])
	}

	// После оплаты заказ закрыт для покупателя и больше не считается бронью.
	if reserved(tea) != 5 || reserved(cup) != 0 {
		t.Fatalf("бронь после правки: чай %v (ждём 5), чашка %v (ждём 0)", reserved(tea), reserved(cup))
	}
	admin.mustDo(200, "PATCH", "/api/admin/orders/1", `{"status":"paid"}`)
	if reserved(tea) != 0 {
		t.Fatalf("бронь после оплаты: чай %v, ждём 0", reserved(tea))
	}
	buyer.mustDo(400, "PATCH", "/api/orders/1", `{`+contacts+`}`)
	buyer.mustDo(400, "POST", "/api/orders/1/cancel", "")
	if o := buyer.mustDo(200, "GET", "/api/orders/1", ""); o["editable"] != false || o["status"] != "paid" {
		t.Fatalf("order = %v", o)
	}

	// Новый заказ покупатель может отменить сам; товар возвращается на склад один раз.
	buyer.mustDo(200, "PUT", "/api/cart/items/"+cup, `{"quantity":1}`)
	checkout("key-0000000000000002")
	if o := buyer.mustDo(200, "POST", "/api/orders/2/cancel", ""); o["status"] != "cancelled" {
		t.Fatalf("order = %v", o)
	}
	buyer.mustDo(200, "POST", "/api/orders/2/cancel", "")
	buyer.mustDo(400, "PATCH", "/api/orders/2", `{`+contacts+`}`)
	if stock(cup) != 1 {
		t.Fatalf("остаток чашек = %v, want 1", stock(cup))
	}
}

func TestGuestCheckout(t *testing.T) {
	base := startServer(t)
	admin := newClient(t, base)
	guest := newClient(t, base)
	stranger := newClient(t, base)

	admin.mustDo(200, "POST", "/api/auth/login", `{"email":"`+adminEmail+`","password":"`+adminPassword+`"}`)
	pid := admin.mustDo(201, "POST", "/api/admin/products", `{"name":"Чай","description":"","priceMinor":150000,"stock":5,"active":true}`)["id"].(string)
	orderCount := func(c *client) int {
		t.Helper()
		req, _ := http.NewRequest("GET", c.base+"/api/orders", nil)
		res, err := c.http.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var orders []map[string]any
		if err := json.NewDecoder(res.Body).Decode(&orders); err != nil || res.StatusCode != 200 {
			t.Fatalf("GET /api/orders: status %d, err %v", res.StatusCode, err)
		}
		return len(orders)
	}

	// Без сессии корзина и заказы пусты, а не закрыты.
	if cart := guest.mustDo(200, "GET", "/api/cart", ""); len(cart["items"].([]any)) != 0 {
		t.Fatalf("cart = %v", cart)
	}
	if orderCount(guest) != 0 {
		t.Fatal("у посетителя без сессии есть заказы")
	}

	// Первое добавление в корзину заводит гостя; аккаунтом он не считается.
	guest.mustDo(200, "PUT", "/api/cart/items/"+pid, `{"quantity":2}`)
	guest.mustDo(401, "GET", "/api/auth/me", "")
	guest.mustDo(404, "GET", "/api/admin/orders", "")

	// Обязательны только имя и телефон; телефон должен быть похож на телефон.
	const key = "guest-key-0123456789"
	guest.mustDo(400, "POST", "/api/orders", `{"customerName":"","phone":"+7 700 000 00 00"}`, "Idempotency-Key", key)
	guest.mustDo(400, "POST", "/api/orders", `{"customerName":"Иван","phone":""}`, "Idempotency-Key", key)
	guest.mustDo(400, "POST", "/api/orders", `{"customerName":"Иван","phone":"12345"}`, "Idempotency-Key", key)
	guest.mustDo(400, "POST", "/api/orders", `{"customerName":"Иван","phone":"позвоните мне"}`, "Idempotency-Key", key)
	order := guest.mustDo(201, "POST", "/api/orders", `{"customerName":"Иван","phone":"+7 (700) 000-00-00"}`, "Idempotency-Key", key)
	if order["address"] != "" || order["totalMinor"].(float64) != 300000 {
		t.Fatalf("order = %v", order)
	}
	guest.mustDo(200, "POST", "/api/orders", `{"customerName":"Иван","phone":"+7 (700) 000-00-00"}`, "Idempotency-Key", key)

	// Гость видит и правит свой заказ, чужой гость — нет.
	guest.mustDo(200, "GET", "/api/orders/1", "")
	guest.mustDo(200, "PATCH", "/api/orders/1", `{"customerName":"Иван","phone":"87000000000","address":"Алматы"}`)
	stranger.mustDo(401, "GET", "/api/orders/1", "")
	stranger.mustDo(200, "PUT", "/api/cart/items/"+pid, `{"quantity":1}`)
	stranger.mustDo(404, "GET", "/api/orders/1", "")
	stranger.mustDo(404, "POST", "/api/orders/1/cancel", "")
	stranger.mustDo(400, "POST", "/api/orders", `{"customerName":"Пётр","phone":"87010000000","status":"paid"}`, "Idempotency-Key", key)

	// Под гостевой записью нельзя войти.
	admin.mustDo(200, "GET", "/api/admin/orders", "")
	guest.mustDo(401, "POST", "/api/auth/login", `{"email":"guest:","password":""}`)

	// Регистрация гостя сохраняет его заказы и корзину.
	guest.mustDo(200, "PUT", "/api/cart/items/"+pid, `{"quantity":1}`)
	guest.mustDo(409, "POST", "/api/auth/register", `{"email":"`+adminEmail+`","password":"some-password"}`)
	me := guest.mustDo(201, "POST", "/api/auth/register", `{"email":"ivan@test.local","password":"ivan-password"}`)
	if me["role"] != "customer" {
		t.Fatalf("user = %v", me)
	}
	guest.mustDo(200, "GET", "/api/auth/me", "")
	if orderCount(guest) != 1 {
		t.Fatal("после регистрации заказ гостя потерялся")
	}
	if cart := guest.mustDo(200, "GET", "/api/cart", ""); len(cart["items"].([]any)) != 1 {
		t.Fatalf("после регистрации корзина гостя потерялась: %v", cart)
	}

	// Вход в существующий аккаунт забирает заказы и корзину гостя.
	stranger.mustDo(201, "POST", "/api/orders", `{"customerName":"Пётр","phone":"87010000000"}`, "Idempotency-Key", "guest-key-0000000002")
	stranger.mustDo(200, "PUT", "/api/cart/items/"+pid, `{"quantity":2}`)
	stranger.mustDo(200, "POST", "/api/auth/login", `{"email":"ivan@test.local","password":"ivan-password"}`)
	if orderCount(stranger) != 2 {
		t.Fatalf("после входа заказов %d, want 2", orderCount(stranger))
	}
	cart := stranger.mustDo(200, "GET", "/api/cart", "")
	if items := cart["items"].([]any); len(items) != 1 || items[0].(map[string]any)["quantity"].(float64) != 2 {
		t.Fatalf("корзина после входа = %v", cart)
	}
}

func TestCategories(t *testing.T) {
	base := startServer(t)
	admin := newClient(t, base)
	guest := newClient(t, base)
	admin.mustDo(200, "POST", "/api/auth/login", `{"email":"`+adminEmail+`","password":"`+adminPassword+`"}`)

	// list читает массив категорий (do разбирает только объекты).
	list := func() []map[string]any {
		t.Helper()
		res, err := http.Get(base + "/api/categories")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out []map[string]any
		if err := json.NewDecoder(res.Body).Decode(&out); err != nil || res.StatusCode != 200 {
			t.Fatalf("GET /api/categories: status %d, err %v", res.StatusCode, err)
		}
		return out
	}
	total := func(c *client, path string) float64 {
		t.Helper()
		return c.mustDo(200, "GET", path, "")["total"].(float64)
	}

	if len(list()) != 0 {
		t.Fatal("в новой базе есть категории")
	}
	admin.mustDo(400, "POST", "/api/admin/categories", `{"name":"  "}`)
	necklaces := fmt.Sprint(admin.mustDo(201, "POST", "/api/admin/categories", `{"name":"Колье"}`)["id"])
	chokers := fmt.Sprint(admin.mustDo(201, "POST", "/api/admin/categories", `{"name":" Браслеты "}`)["id"])
	admin.mustDo(400, "POST", "/api/admin/categories", `{"name":"Колье"}`)
	admin.mustDo(400, "PUT", "/api/admin/categories/"+chokers, `{"name":"Колье"}`)
	admin.mustDo(404, "PUT", "/api/admin/categories/999", `{"name":"Кольца"}`)
	admin.mustDo(200, "PUT", "/api/admin/categories/"+chokers, `{"name":"Чокеры"}`)
	// Список — по алфавиту, виден всем.
	if got := list(); len(got) != 2 || got[0]["name"] != "Колье" || got[1]["name"] != "Чокеры" {
		t.Fatalf("categories = %v", got)
	}

	product := func(name, category string) string {
		return `{"name":"` + name + `","description":"","priceMinor":150000,"stock":5,"active":true,"categoryId":` + category + `}`
	}
	admin.mustDo(400, "POST", "/api/admin/products", product("Колье", "999"))
	necklace := admin.mustDo(201, "POST", "/api/admin/products", product("Колье на шнуре", necklaces))
	if fmt.Sprint(necklace["categoryId"]) != necklaces {
		t.Fatalf("product = %v", necklace)
	}
	choker := admin.mustDo(201, "POST", "/api/admin/products", product("Чокер", "null"))["id"].(string)
	if p := guest.mustDo(200, "GET", "/api/products/"+choker, ""); p["categoryId"] != nil {
		t.Fatalf("товар без категории: %v", p)
	}
	admin.mustDo(400, "PUT", "/api/admin/products/"+choker, product("Чокер", "999"))
	admin.mustDo(200, "PUT", "/api/admin/products/"+choker, product("Чокер", chokers))

	// Каталог фильтруется по категории; мусор в параметре ничего не находит.
	if total(guest, "/api/products") != 2 || total(guest, "/api/products?category="+necklaces) != 1 ||
		total(guest, "/api/products?category="+chokers+"&q=чок") != 1 || total(guest, "/api/products?category="+chokers+"&q=колье") != 0 {
		t.Fatal("фильтр по категории работает неверно")
	}
	for _, bad := range []string{"999", "abc", "-1", "1%20OR%201=1"} {
		if total(guest, "/api/products?category="+bad) != 0 {
			t.Errorf("category=%s нашла товары", bad)
		}
	}

	// Удаление категории не удаляет товары: они остаются без категории.
	admin.mustDo(204, "DELETE", "/api/admin/categories/"+chokers, "")
	admin.mustDo(404, "DELETE", "/api/admin/categories/"+chokers, "")
	if p := guest.mustDo(200, "GET", "/api/products/"+choker, ""); p["categoryId"] != nil {
		t.Fatalf("после удаления категории: %v", p)
	}
	if total(guest, "/api/products") != 2 || len(list()) != 1 {
		t.Fatal("удаление категории задело товары или не удалило категорию")
	}
}

func TestProductLabelsAndStockOrder(t *testing.T) {
	base := startServer(t)
	admin := newClient(t, base)
	guest := newClient(t, base)
	admin.mustDo(200, "POST", "/api/auth/login", `{"email":"`+adminEmail+`","password":"`+adminPassword+`"}`)

	product := func(name string, stock int, extra string) string {
		return fmt.Sprintf(`{"name":%q,"description":"","priceMinor":150000,"stock":%d,"active":true%s}`, name, stock, extra)
	}
	// Лейбл: текст и цвет из палитры; без цвета берётся цвет по умолчанию.
	admin.mustDo(400, "POST", "/api/admin/products", product("Кольцо", 1, `,"label":"Последний товар","labelColor":"#ff0000"`))
	admin.mustDo(400, "POST", "/api/admin/products", product("Кольцо", 1, `,"label":"`+strings.Repeat("я", 31)+`"`))
	old := admin.mustDo(201, "POST", "/api/admin/products", product("Кольцо", 1, `,"label":" Последний товар ","labelColor":"red"`))
	if old["label"] != "Последний товар" || old["labelColor"] != "red" {
		t.Fatalf("product = %v", old)
	}
	soldOut := admin.mustDo(201, "POST", "/api/admin/products", product("Серьги", 0, `,"label":"Хит"`))
	if soldOut["labelColor"] != "green" {
		t.Fatalf("цвет по умолчанию: %v", soldOut)
	}
	plain := admin.mustDo(201, "POST", "/api/admin/products", product("Браслет", 3, `,"labelColor":"gold"`))
	if plain["label"] != "" || plain["labelColor"] != "" {
		t.Fatalf("товар без лейбла: %v", plain)
	}
	// Лейбл виден покупателю и снимается пустой строкой.
	if p := guest.mustDo(200, "GET", "/api/products/"+old["id"].(string), ""); p["label"] != "Последний товар" {
		t.Fatalf("product = %v", p)
	}
	if p := admin.mustDo(200, "PUT", "/api/admin/products/"+old["id"].(string), product("Кольцо", 1, "")); p["label"] != "" || p["labelColor"] != "" {
		t.Fatalf("лейбл не снялся: %v", p)
	}

	// Сначала товары в наличии (от новых к старым), потом те, которых нет.
	items := guest.mustDo(200, "GET", "/api/products", "")["items"].([]any)
	var names []string
	for _, it := range items {
		names = append(names, it.(map[string]any)["name"].(string))
	}
	if want := []string{"Браслет", "Кольцо", "Серьги"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("порядок = %v, want %v", names, want)
	}
}

// upload отправляет файл в поле image, как форма в админке.
func (c *client) upload(path string, content []byte) (int, map[string]any) {
	c.t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, _ := form.CreateFormFile("image", "photo")
	part.Write(content)
	form.Close()
	req, _ := http.NewRequest("POST", c.base+path, &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func TestProductImages(t *testing.T) {
	base := startServer(t)
	admin := newClient(t, base)
	guest := newClient(t, base)
	admin.mustDo(200, "POST", "/api/auth/login", `{"email":"`+adminEmail+`","password":"`+adminPassword+`"}`)
	pid := admin.mustDo(201, "POST", "/api/admin/products", `{"name":"Чай","description":"","priceMinor":150000,"stock":5,"active":true}`)["id"].(string)
	other := admin.mustDo(201, "POST", "/api/admin/products", `{"name":"Чашка","description":"","priceMinor":150000,"stock":5,"active":true}`)["id"].(string)

	// Настоящая маленькая картинка; разные n — разные фото.
	png := func(n byte) []byte {
		img := image.NewRGBA(image.Rect(0, 0, 4, 4))
		img.Set(0, 0, color.RGBA{R: n, A: 255})
		var buf bytes.Buffer
		if err := pngenc.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	add := func(product string, n byte) map[string]any {
		t.Helper()
		status, out := admin.upload("/api/admin/products/"+product+"/images", png(n))
		if status != 201 {
			t.Fatalf("upload: status %d, body %v", status, out)
		}
		return out
	}
	// urls и ids — галерея товара по порядку, как её видит покупатель.
	gallery := func(product string) (urls []string, ids []string, main string) {
		t.Helper()
		p := guest.mustDo(200, "GET", "/api/products/"+product, "")
		for _, img := range p["images"].([]any) {
			img := img.(map[string]any)
			urls = append(urls, img["url"].(string))
			ids = append(ids, fmt.Sprint(img["id"]))
		}
		return urls, ids, p["imageUrl"].(string)
	}
	served := func(url string) int {
		t.Helper()
		res, err := http.Get(base + url)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}

	if urls, _, main := gallery(pid); len(urls) != 0 || main != "" {
		t.Fatalf("у нового товара есть фото: %v, %q", urls, main)
	}
	// Ни текст, ни файл с сигнатурой PNG, но без картинки внутри не принимаются.
	for _, junk := range [][]byte{[]byte("не картинка"), []byte("\x89PNG\r\n\x1a\nмусор")} {
		if status, _ := admin.upload("/api/admin/products/"+pid+"/images", junk); status != 400 {
			t.Fatalf("не картинка: status %d, want 400", status)
		}
	}
	if status, _ := guest.upload("/api/admin/products/"+pid+"/images", png(0)); status != 404 {
		t.Fatalf("загрузка гостем: status %d, want 404", status)
	}

	// Первое фото становится главным, остальные идут за ним по порядку.
	for n := byte(1); n <= 3; n++ {
		add(pid, n)
	}
	urls, ids, main := gallery(pid)
	if len(urls) != 3 || main != urls[0] || served(urls[2]) != 200 {
		t.Fatalf("галерея = %v, главное %q", urls, main)
	}
	// Главное фото есть и в каталоге, где галерея не отдаётся.
	for _, it := range guest.mustDo(200, "GET", "/api/products", "")["items"].([]any) {
		if it := it.(map[string]any); it["id"] == pid && it["imageUrl"] != main {
			t.Fatalf("в каталоге главное фото %v, want %q", it["imageUrl"], main)
		}
	}
	// Правка товара фото не трогает.
	admin.mustDo(200, "PUT", "/api/admin/products/"+pid, `{"name":"Чай зелёный","description":"","priceMinor":150000,"stock":5,"active":true}`)
	if _, _, got := gallery(pid); got != main {
		t.Fatalf("после правки товара главное фото %q, want %q", got, main)
	}

	// Сделать главным третье: оно встаёт первым.
	admin.mustDo(200, "POST", "/api/admin/products/"+pid+"/images/"+ids[2]+"/main", "")
	if got, _, gotMain := gallery(pid); gotMain != urls[2] || !reflect.DeepEqual(got, []string{urls[2], urls[0], urls[1]}) {
		t.Fatalf("после смены главного: %v, главное %q", got, gotMain)
	}
	// Чужое фото через другой товар не удалить и не назначить.
	admin.mustDo(404, "DELETE", "/api/admin/products/"+other+"/images/"+ids[0], "")
	admin.mustDo(404, "POST", "/api/admin/products/"+other+"/images/"+ids[0]+"/main", "")

	// Удаление главного: файл стирается, главным становится следующее.
	admin.mustDo(200, "DELETE", "/api/admin/products/"+pid+"/images/"+ids[2], "")
	admin.mustDo(404, "DELETE", "/api/admin/products/"+pid+"/images/"+ids[2], "")
	if got, _, gotMain := gallery(pid); len(got) != 2 || gotMain != urls[0] || served(urls[2]) != 404 {
		t.Fatalf("после удаления главного: %v, главное %q, файл %d", got, gotMain, served(urls[2]))
	}

	// Больше десяти фото не добавить.
	for n := byte(10); n < 18; n++ {
		add(pid, n)
	}
	if status, _ := admin.upload("/api/admin/products/"+pid+"/images", png(99)); status != 400 {
		t.Fatalf("одиннадцатое фото: status %d, want 400", status)
	}

	// Удаление товара навсегда стирает все его файлы.
	all, _, _ := gallery(pid)
	admin.mustDo(204, "DELETE", "/api/admin/products/"+pid+"/permanent", "")
	for _, url := range all {
		if served(url) != 404 {
			t.Fatalf("файл %s остался после удаления товара", url)
		}
	}
}
