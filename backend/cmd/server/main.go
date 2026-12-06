// Точка входа: собирает зависимости (composition root) и запускает HTTP-сервер.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"eclat/internal/repository/sqlite"
	"eclat/internal/security"
	"eclat/internal/storage"
	"eclat/internal/transport/httpapi"
	"eclat/internal/usecase"
)

const sessionTTL = 30 * 24 * time.Hour

// Заказ, который за это время не отметили оплаченным, отменяется сам,
// и товар возвращается на склад.
const unpaidOrderTTL = time.Hour

// Лимит запросов к API с одного адреса: в среднем 2 в секунду. Запас в 10 запросов
// нужен, чтобы обычная загрузка страницы (несколько запросов разом) не упиралась в лимит.
const (
	apiRatePerSecond = 2
	apiBurst         = 10
)

func main() {
	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := sqlite.Open(ctx, env("DB_PATH", "data/eclat.db"))
	if err != nil {
		return err
	}
	defer db.Close()

	images, err := storage.NewLocal(env("UPLOAD_DIR", "data/uploads"))
	if err != nil {
		return err
	}

	products := sqlite.NewProductRepo(db)
	cart := sqlite.NewCartRepo(db)
	orders := usecase.NewOrderService(sqlite.NewOrderRepo(db), cart, products, db)

	auth := usecase.NewAuthService(sqlite.NewUserRepo(db), sqlite.NewSessionRepo(db), security.BcryptHasher{}, sessionTTL)

	if email, password := os.Getenv("ADMIN_EMAIL"), os.Getenv("ADMIN_PASSWORD"); email != "" && password != "" {
		created, err := auth.EnsureAdmin(ctx, email, password)
		if err != nil {
			return err
		}
		if created {
			slog.Info("admin created", "email", email)
		}
	} else {
		slog.Warn("ADMIN_EMAIL/ADMIN_PASSWORD не заданы — администратор не создаётся")
	}

	cookieSecure, _ := strconv.ParseBool(env("COOKIE_SECURE", "false"))
	api := httpapi.New(httpapi.Options{
		Auth:         auth,
		Products:     usecase.NewProductService(products, images),
		Categories:   usecase.NewCategoryService(sqlite.NewCategoryRepo(db)),
		Cart:         usecase.NewCartService(cart, products),
		Orders:       orders,
		UploadDir:    images.Dir(),
		CookieSecure: cookieSecure,
		APIRate:      apiRatePerSecond,
		APIBurst:     apiBurst,
	})

	go func() {
		for {
			if err := auth.CleanupSessions(ctx); err != nil && ctx.Err() == nil {
				slog.Error("cleanup sessions", "err", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Hour):
			}
		}
	}()

	go func() {
		for {
			if n, err := orders.CancelUnpaid(ctx, unpaidOrderTTL); err != nil && ctx.Err() == nil {
				slog.Error("cancel unpaid orders", "err", err)
			} else if n > 0 {
				slog.Info("unpaid orders cancelled", "count", n)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Minute):
			}
		}
	}()

	srv := &http.Server{
		Addr:              env("ADDR", ":8080"),
		Handler:           api.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		srv.Shutdown(shutdownCtx)
	}()

	slog.Info("listening", "addr", srv.Addr)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
