// Package ratelimit provides a per-IP token-bucket HTTP middleware backed by
// golang.org/x/time/rate. Stale entries are evicted by a janitor goroutine
// bound to the supplied context, so the limiter map stays bounded.
package ratelimit

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/time/rate"
)

// Config controls per-IP rate limiting.
type Config struct {
	// RPS is the steady-state allowance per IP.
	RPS float64
	// Burst is the token-bucket capacity per IP.
	Burst int
	// PerIPTTL is how long an idle limiter is kept before eviction.
	PerIPTTL time.Duration
	// TrustForwardedFor toggles trust of the X-Forwarded-For header for IP extraction.
	// Enable only when running behind a trusted proxy.
	TrustForwardedFor bool
}

func (c Config) Validate() error {
	if c.RPS <= 0 {
		return errors.New("ratelimit: rps must be > 0")
	}
	if c.Burst <= 0 {
		return errors.New("ratelimit: burst must be > 0")
	}
	if c.PerIPTTL <= 0 {
		return errors.New("ratelimit: per_ip_ttl must be > 0")
	}
	return nil
}

type limiterEntry struct {
	limiter  *rate.Limiter
	lastSeen atomic.Int64
}

// Middleware wires per-IP token buckets and 429 responses into an HTTP handler chain.
type Middleware struct {
	cfg      Config
	limiters sync.Map // map[string]*limiterEntry
}

// New constructs the middleware and starts a janitor bound to ctx that evicts
// limiters idle for longer than cfg.PerIPTTL. The janitor stops when ctx is
// cancelled.
func New(ctx context.Context, cfg Config) (*Middleware, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	m := &Middleware{cfg: cfg}
	go m.runJanitor(ctx)
	return m, nil
}

// Handler returns the http middleware function.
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
	now := time.Now().UnixNano()

	if entry, ok := m.limiters.Load(ip); ok {
		e := entry.(*limiterEntry) //nolint:errcheck // sync.Map invariant
		e.lastSeen.Store(now)
		return e.limiter.Allow()
	}

	fresh := &limiterEntry{limiter: rate.NewLimiter(rate.Limit(m.cfg.RPS), m.cfg.Burst)}
	fresh.lastSeen.Store(now)
	actual, _ := m.limiters.LoadOrStore(ip, fresh)
	e := actual.(*limiterEntry) //nolint:errcheck // sync.Map invariant
	e.lastSeen.Store(now)
	return e.limiter.Allow()
}

const janitorTTLDivisor = 4

func (m *Middleware) runJanitor(ctx context.Context) {
	interval := m.cfg.PerIPTTL / janitorTTLDivisor
	if interval > time.Minute {
		interval = time.Minute
	}
	if interval <= 0 {
		interval = time.Second
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.evictStale(time.Now().UnixNano())
		}
	}
}

func (m *Middleware) evictStale(nowNs int64) {
	cutoff := nowNs - m.cfg.PerIPTTL.Nanoseconds()
	m.limiters.Range(func(key, value any) bool {
		e := value.(*limiterEntry) //nolint:errcheck // sync.Map invariant
		if e.lastSeen.Load() < cutoff {
			m.limiters.Delete(key)
		}
		return true
	})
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
