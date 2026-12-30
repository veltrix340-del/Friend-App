package middleware

import (
	"net"
	"net/http"
	"sync"
	"time"

	"travel-backend/pkg/response"
)

type bucket struct {
	count int
	reset time.Time
}

// RateLimit applies a lightweight fixed-window per-IP limit (no Redis required).
func RateLimit(maxRequests int, window time.Duration) func(http.Handler) http.Handler {
	var mu sync.Mutex
	clients := map[string]*bucket{}

	go func() {
		ticker := time.NewTicker(window)
		defer ticker.Stop()
		for range ticker.C {
			now := time.Now()
			mu.Lock()
			for ip, b := range clients {
				if now.After(b.reset) {
					delete(clients, ip)
				}
			}
			mu.Unlock()
		}
	}()

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := r.RemoteAddr
			if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
				ip = host
			}
			now := time.Now()
			mu.Lock()
			b, ok := clients[ip]
			if !ok || now.After(b.reset) {
				b = &bucket{count: 0, reset: now.Add(window)}
				clients[ip] = b
			}
			b.count++
			allowed := b.count <= maxRequests
			mu.Unlock()

			if !allowed {
				response.Error(w, http.StatusTooManyRequests, "too many requests, please slow down")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// MaxBodySize protects modest servers from oversized request payloads.
func MaxBodySize(limitBytes int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Body = http.MaxBytesReader(w, r.Body, limitBytes)
			next.ServeHTTP(w, r)
		})
	}
}

