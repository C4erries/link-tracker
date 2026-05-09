package ratelimit

import (
	"errors"
	"net"
	"net/http"
	"strings"

	lru "github.com/hashicorp/golang-lru/v2"
	"golang.org/x/time/rate"
)

type Config struct {
	RPS               float64
	Burst             int
	MaxIPs            int
	TrustForwardedFor bool
}

func (c Config) Validate() error {
	if c.RPS <= 0 {
		return errors.New("ratelimit: rps must be > 0")
	}
	if c.Burst <= 0 {
		return errors.New("ratelimit: burst must be > 0")
	}
	if c.MaxIPs <= 0 {
		return errors.New("ratelimit: max_ips must be > 0")
	}
	return nil
}

type Middleware struct {
	cfg      Config
	limiters *lru.Cache[string, *rate.Limiter]
}

func New(cfg Config) (*Middleware, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	// LRU необходим для защиты от утечек памяти (OOM) при DDoS-атаках.
	// Если TrustForwardedFor = true, злоумышленник может присылать новый
	// X-Forwarded-For IP в каждом запросе. LRU автоматически вытеснит старые
	// адреса и строго удержит потребление памяти в пределах MaxIPs
	limiters, err := lru.New[string, *rate.Limiter](cfg.MaxIPs)
	if err != nil {
		return nil, err
	}

	return &Middleware{
		cfg:      cfg,
		limiters: limiters,
	}, nil
}

func (m *Middleware) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := realIP(r, m.cfg.TrustForwardedFor)
		if !m.allow(ip) {
			w.Header().Set("Retry-After", "1")
			http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (m *Middleware) allow(ip string) bool {
	if limiter, ok := m.limiters.Get(ip); ok {
		return limiter.Allow()
	}

	fresh := rate.NewLimiter(rate.Limit(m.cfg.RPS), m.cfg.Burst)
	if prev, ok, _ := m.limiters.PeekOrAdd(ip, fresh); ok {
		return prev.Allow()
	}

	return fresh.Allow()
}

func realIP(r *http.Request, trustForwardedFor bool) string {
	if trustForwardedFor {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			if ip := strings.TrimSpace(parts[0]); ip != "" {
				return ip
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
