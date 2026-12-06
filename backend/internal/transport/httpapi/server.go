// Package httpapi — HTTP-слой: разбирает запросы, вызывает use case'ы
// и превращает их результаты в JSON. Бизнес-логики здесь нет.
package httpapi

import (
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"eclat/internal/domain"
	"eclat/internal/storage"
	"eclat/internal/usecase"
)

const sessionCookie = "session"

type Server struct {
	auth         *usecase.AuthService
	products     *usecase.ProductService
	categories   *usecase.CategoryService
	cart         *usecase.CartService
	orders       *usecase.OrderService
	uploadDir    string
	cookieSecure bool

	// Защита от перебора паролей и массовой регистрации.
	authByIP     *rateLimiter // вход и регистрация с одного адреса
	loginByEmail *rateLimiter // попытки входа в один аккаунт

	// Заказ можно оформить без регистрации, поэтому гостевые аккаунты и заказы
	// с одного адреса ограничены: иначе скрипт завалит базу и админку мусором.
	guestsByIP *rateLimiter
	ordersByIP *rateLimiter

	// Общий лимит частоты запросов к API с одного адреса; nil — выключен.
	apiByIP *tokenBucket
}

type Options struct {
	Auth         *usecase.AuthService
	Products     *usecase.ProductService
	Categories   *usecase.CategoryService
	Cart         *usecase.CartService
	Orders       *usecase.OrderService
	UploadDir    string
	CookieSecure bool
	// APIRate — сколько запросов к API в секунду разрешено одному адресу в среднем,
	// APIBurst — сколько можно сделать разом. APIRate == 0 выключает лимит.
	APIRate  float64
	APIBurst int
}

func New(o Options) *Server {
	var apiByIP *tokenBucket
	if o.APIRate > 0 {
		apiByIP = newTokenBucket(o.APIRate, max(o.APIBurst, 1))
	}
	return &Server{
		apiByIP:      apiByIP,
		auth:         o.Auth,
		products:     o.Products,
		categories:   o.Categories,
		cart:         o.Cart,
		orders:       o.Orders,
		uploadDir:    o.UploadDir,
		cookieSecure: o.CookieSecure,
		authByIP:     newRateLimiter(30, time.Minute),
		loginByEmail: newRateLimiter(10, 15*time.Minute),
		guestsByIP:   newRateLimiter(20, 10*time.Minute),
		ordersByIP:   newRateLimiter(10, 10*time.Minute),
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("POST /api/auth/register", s.register)
	mux.HandleFunc("POST /api/auth/login", s.login)
	mux.HandleFunc("POST /api/auth/logout", s.logout)
	mux.Handle("GET /api/auth/me", s.authed(s.me))

	mux.HandleFunc("GET /api/products", s.listProducts)
	mux.HandleFunc("GET /api/products/{id}", s.getProduct)
	mux.HandleFunc("GET /api/categories", s.listCategories)

	// Корзина и заказы доступны и без регистрации: первое добавление в корзину
	// заводит гостевой аккаунт, а до него корзина и список заказов просто пусты.
	mux.Handle("GET /api/cart", s.visitor(s.getCart, cartDTO{Items: []cartItemDTO{}}))
	mux.Handle("PUT /api/cart/items/{productID}", s.orGuest(s.setCartItem))
	mux.Handle("DELETE /api/cart/items/{productID}", s.authed(s.removeCartItem))

	mux.Handle("POST /api/orders", s.authed(s.checkout))
	mux.Handle("GET /api/orders", s.visitor(s.listMyOrders, []orderDTO{}))
	mux.Handle("GET /api/orders/{id}", s.authed(s.getOrder))
	mux.Handle("PATCH /api/orders/{id}", s.authed(s.updateOrder))
	mux.Handle("POST /api/orders/{id}/cancel", s.authed(s.cancelOrder))

	mux.Handle("GET /api/admin/products", s.admin(s.adminListProducts))
	mux.Handle("GET /api/admin/products/{id}", s.admin(s.adminGetProduct))
	mux.Handle("POST /api/admin/products", s.admin(s.createProduct))
	mux.Handle("PUT /api/admin/products/{id}", s.admin(s.updateProduct))
	mux.Handle("DELETE /api/admin/products/{id}", s.admin(s.trashProduct))
	mux.Handle("POST /api/admin/products/{id}/restore", s.admin(s.restoreProduct))
	mux.Handle("DELETE /api/admin/products/{id}/permanent", s.admin(s.deleteProductPermanently))
	mux.Handle("POST /api/admin/products/{id}/images", s.admin(s.uploadProductImage))
	mux.Handle("DELETE /api/admin/products/{id}/images/{imageID}", s.admin(s.deleteProductImage))
	mux.Handle("POST /api/admin/products/{id}/images/{imageID}/main", s.admin(s.setMainProductImage))
	mux.Handle("POST /api/admin/categories", s.admin(s.createCategory))
	mux.Handle("PUT /api/admin/categories/{id}", s.admin(s.renameCategory))
	mux.Handle("DELETE /api/admin/categories/{id}", s.admin(s.deleteCategory))
	mux.Handle("GET /api/admin/orders", s.admin(s.adminListOrders))
	mux.Handle("PATCH /api/admin/orders/{id}", s.admin(s.setOrderStatus))
	mux.Handle("DELETE /api/admin/orders/{id}", s.admin(s.deleteOrder))

	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeErrorBody(w, http.StatusNotFound, "not_found", "Не найдено")
	})

	uploads := http.StripPrefix(storage.URLPrefix, http.FileServer(noListing{http.Dir(s.uploadDir)}))
	mux.Handle("GET "+storage.URLPrefix, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		uploads.ServeHTTP(w, r)
	}))

	// Защита от CSRF: небезопасные методы с чужого origin отклоняются
	// (по заголовкам Sec-Fetch-Site / Origin). Cookie к тому же SameSite=Lax.
	csrf := http.NewCrossOriginProtection()
	return recoverer(logger(s.limitAPI(csrf.Handler(mux))))
}

type userHandler func(w http.ResponseWriter, r *http.Request, u *domain.User)

// currentUser возвращает владельца сессии из cookie: покупателя, администратора
// или гостя. Без сессии — domain.ErrUnauthorized.
func (s *Server) currentUser(r *http.Request) (*domain.User, error) {
	var token string
	if c, err := r.Cookie(sessionCookie); err == nil {
		token = c.Value
	}
	return s.auth.Authenticate(r.Context(), token)
}

// visitor — как authed, но посетителю без сессии вместо 401 отдаёт empty:
// у того, кто ещё ничего не положил в корзину, нет ни корзины, ни заказов.
func (s *Server) visitor(next userHandler, empty any) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, err := s.currentUser(r)
		switch {
		case errors.Is(err, domain.ErrUnauthorized):
			writeJSON(w, http.StatusOK, empty)
		case err != nil:
			writeError(w, r, err)
		default:
			next(w, r, u)
		}
	})
}

// orGuest — как authed, но посетителю без сессии заводит гостевой аккаунт.
func (s *Server) orGuest(next userHandler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, err := s.currentUser(r)
		if errors.Is(err, domain.ErrUnauthorized) {
			if !s.guestsByIP.allow(clientIP(r)) {
				tooManyRequests(w)
				return
			}
			var token string
			if u, token, err = s.auth.StartGuest(r.Context()); err == nil {
				s.setSessionCookie(w, token)
			}
		}
		if err != nil {
			writeError(w, r, err)
			return
		}
		next(w, r, u)
	})
}

// authed пропускает только посетителей с сессией (в том числе гостевой) и передаёт
// их в обработчик. Если задан ifGuest, посетителю без сессии вместо 401 отдаётся эта ошибка.
func (s *Server) authed(next userHandler, ifGuest ...error) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, err := s.currentUser(r)
		if err != nil {
			if len(ifGuest) > 0 && errors.Is(err, domain.ErrUnauthorized) {
				err = ifGuest[0]
			}
			writeError(w, r, err)
			return
		}
		next(w, r, u)
	})
}

// admin пропускает только администраторов. Гостю и покупателю отвечает 404,
// как на несуществующий адрес: по ответу не понять, что админка тут есть.
func (s *Server) admin(next userHandler) http.Handler {
	return s.authed(func(w http.ResponseWriter, r *http.Request, u *domain.User) {
		if !u.IsAdmin() {
			writeError(w, r, domain.ErrNotFound)
			return
		}
		next(w, r, u)
	}, domain.ErrNotFound)
}

// noListing запрещает показывать содержимое каталога загрузок.
type noListing struct{ fs http.FileSystem }

func (n noListing) Open(name string) (http.File, error) {
	f, err := n.fs.Open(name)
	if err != nil {
		return nil, err
	}
	if st, err := f.Stat(); err != nil || st.IsDir() {
		f.Close()
		return nil, fs.ErrNotExist
	}
	return f, nil
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func logger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		slog.Info("http", "method", r.Method, "path", r.URL.Path, "status", rec.status, "dur", time.Since(start).Round(time.Millisecond))
	})
}

func recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				slog.Error("panic", "value", v, "stack", string(debug.Stack()))
				writeErrorBody(w, http.StatusInternalServerError, "internal", "Внутренняя ошибка сервера")
			}
		}()
		next.ServeHTTP(w, r)
	})
}
