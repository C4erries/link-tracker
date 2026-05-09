package ratelimit_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/pkg/reliability/ratelimit"
)

func okHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
}

func newRequest(t *testing.T, remoteAddr string) *http.Request {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = remoteAddr
	return req
}

// TC-3.1 Превышение лимита
func TestMiddleware_BurstThenLimits(t *testing.T) {
	mw, err := ratelimit.New(ratelimit.Config{
		RPS:    1,
		Burst:  3,
		MaxIPs: 16,
	})
	require.NoError(t, err)

	h := mw.Handler(okHandler())

	codes := make(map[int]int)
	for range 5 {
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, newRequest(t, "10.0.0.1:1234"))
		codes[rr.Code]++
	}

	require.Equal(t, 3, codes[http.StatusOK], "burst should allow exactly Burst requests")
	require.Equal(t, 2, codes[http.StatusTooManyRequests], "remaining must be rejected")
}

func TestMiddleware_DifferentIPs_IndependentLimits(t *testing.T) {
	mw, err := ratelimit.New(ratelimit.Config{
		RPS:    1,
		Burst:  1,
		MaxIPs: 16,
	})
	require.NoError(t, err)
	h := mw.Handler(okHandler())

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, newRequest(t, "10.0.0.1:1111"))
	require.Equal(t, http.StatusOK, rr.Code)

	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, newRequest(t, "10.0.0.2:2222"))
	require.Equal(t, http.StatusOK, rr.Code)

	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, newRequest(t, "10.0.0.1:1111"))
	require.Equal(t, http.StatusTooManyRequests, rr.Code)
}

func TestMiddleware_TrustForwardedFor(t *testing.T) {
	mw, err := ratelimit.New(ratelimit.Config{
		RPS:               1,
		Burst:             1,
		MaxIPs:            16,
		TrustForwardedFor: true,
	})
	require.NoError(t, err)
	h := mw.Handler(okHandler())

	req := newRequest(t, "10.0.0.99:9999")
	req.Header.Set("X-Forwarded-For", "203.0.113.7, 10.0.0.99")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code)

	req = newRequest(t, "10.0.0.99:9999")
	req.Header.Set("X-Forwarded-For", "203.0.113.7")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusTooManyRequests, rr.Code, "same forwarded IP should share bucket")
}

func TestMiddleware_RateLimitResponse(t *testing.T) {
	mw, err := ratelimit.New(ratelimit.Config{
		RPS:    1,
		Burst:  1,
		MaxIPs: 16,
	})
	require.NoError(t, err)
	h := mw.Handler(okHandler())

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, newRequest(t, "10.0.0.1:1234"))
	require.Equal(t, http.StatusOK, rr.Code)

	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, newRequest(t, "10.0.0.1:1234"))
	require.Equal(t, http.StatusTooManyRequests, rr.Code)
	require.Equal(t, "1", rr.Header().Get("Retry-After"))
}

func TestNew_InvalidConfig(t *testing.T) {
	_, err := ratelimit.New(ratelimit.Config{RPS: 0, Burst: 1, MaxIPs: 1})
	require.Error(t, err)

	_, err = ratelimit.New(ratelimit.Config{RPS: 1, Burst: 0, MaxIPs: 1})
	require.Error(t, err)

	_, err = ratelimit.New(ratelimit.Config{RPS: 1, Burst: 1, MaxIPs: 0})
	require.Error(t, err)
}
