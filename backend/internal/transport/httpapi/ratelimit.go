package httpapi

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const rateLimiterMaxKeys = 10_000

// rateLimiter — счётчик «не больше limit событий за окно per» на ключ.
// Хранится в памяти процесса: при нескольких экземплярах бэкенда лимит
// нужно будет вынести в общее хранилище.
type rateLimiter struct {
	mu    sync.Mutex
	limit int
	per   time.Duration
	hits  map[string]*rateWindow
}

type rateWindow struct {
	count   int
	resetAt time.Time
}

func newRateLimiter(limit int, per time.Duration) *rateLimiter {
	return &rateLimiter{limit: limit, per: per, hits: make(map[string]*rateWindow)}
}

func (l *rateLimiter) allow(key string) bool {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()

	if len(l.hits) >= rateLimiterMaxKeys {
		for k, w := range l.hits {
			if now.After(w.resetAt) {
				delete(l.hits, k)
			}
		}
	}
	w := l.hits[key]
	if w == nil || now.After(w.resetAt) {
		w = &rateWindow{resetAt: now.Add(l.per)}
		l.hits[key] = w
	}
	w.count++
	return w.count <= l.limit
}

// tokenBucket ограничивает частоту запросов на ключ: в среднем rate в секунду,
// но разом можно потратить до burst накопленных «жетонов». Запас нужен, потому
// что одна открытая страница сразу делает несколько запросов.
// Как и rateLimiter, живёт в памяти процесса.
type tokenBucket struct {
	mu      sync.Mutex
	rate    float64
	burst   float64
	buckets map[string]*bucket
}

type bucket struct {
	tokens float64
	last   time.Time
}

func newTokenBucket(rate float64, burst int) *tokenBucket {
	return &tokenBucket{rate: rate, burst: float64(burst), buckets: make(map[string]*bucket)}
}

func (l *tokenBucket) allow(key string) bool {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()

	if len(l.buckets) >= rateLimiterMaxKeys {
		// Выбрасываем тех, кто давно молчит: их запас всё равно уже полон.
		for k, b := range l.buckets {
			if now.Sub(b.last).Seconds()*l.rate >= l.burst {
				delete(l.buckets, k)
			}
		}
	}
	b := l.buckets[key]
	if b == nil {
		b = &bucket{tokens: l.burst, last: now}
		l.buckets[key] = b
	}
	b.tokens = min(l.burst, b.tokens+now.Sub(b.last).Seconds()*l.rate)
	b.last = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// limitAPI отклоняет слишком частые запросы к API с одного адреса кодом 429.
func (s *Server) limitAPI(next http.Handler) http.Handler {
	if s.apiByIP == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") && !s.apiByIP.allow(clientIP(r)) {
			w.Header().Set("Retry-After", "1")
			writeErrorBody(w, http.StatusTooManyRequests, "rate_limited", "Слишком много запросов. Подождите пару секунд и попробуйте снова")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// clientIP возвращает адрес клиента. Бэкенд доступен только через nginx,
// который дописывает реальный адрес последним в X-Forwarded-For; более ранние
// элементы заголовка клиент может подделать, поэтому берём именно последний.
func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		return strings.TrimSpace(parts[len(parts)-1])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
