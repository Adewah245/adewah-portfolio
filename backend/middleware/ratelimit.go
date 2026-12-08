package middleware

import (
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"adewah-portfolio/backend/handlers"
)

type rateWindow struct {
	started time.Time
	count   int
}

type rateLimiter struct {
	mu       sync.Mutex
	windows  map[string]rateWindow
	limit    int
	duration time.Duration
	requests uint64
}

func RateLimit(limit int, duration time.Duration) func(http.Handler) http.Handler {
	return RateLimitBy(limit, duration, clientAddress)
}

func RateLimitBy(limit int, duration time.Duration, keyFor func(*http.Request) string) func(http.Handler) http.Handler {
	if keyFor == nil {
		keyFor = clientAddress
	}
	limiter := &rateLimiter{
		windows:  make(map[string]rateWindow),
		limit:    limit,
		duration: duration,
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			now := time.Now()
			key := keyFor(r) + ":" + r.URL.Path
			allowed, retryAfter := limiter.allow(key, now)
			if !allowed {
				w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
				handlers.WriteError(w, http.StatusTooManyRequests, "rate_limited", "Too many requests. Please try again later.")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (limiter *rateLimiter) allow(key string, now time.Time) (bool, int) {
	limiter.mu.Lock()
	defer limiter.mu.Unlock()

	limiter.requests++
	if limiter.requests%256 == 0 {
		for currentKey, window := range limiter.windows {
			if now.Sub(window.started) >= limiter.duration {
				delete(limiter.windows, currentKey)
			}
		}
	}
	window, exists := limiter.windows[key]
	if !exists || now.Sub(window.started) >= limiter.duration {
		if len(limiter.windows) >= 20_000 && !exists {
			return false, int(limiter.duration.Seconds())
		}
		limiter.windows[key] = rateWindow{started: now, count: 1}
		return true, 0
	}
	if window.count >= limiter.limit {
		retry := int(limiter.duration.Seconds() - now.Sub(window.started).Seconds())
		if retry < 1 {
			retry = 1
		}
		return false, retry
	}
	window.count++
	limiter.windows[key] = window
	return true, 0
}

func clientAddress(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		if r.RemoteAddr == "" {
			return "unknown"
		}
		return r.RemoteAddr
	}
	return host
}
