package reliability

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/avast/retry-go/v5"
	"github.com/sony/gobreaker/v2"
)

type timeoutRT struct {
	next    http.RoundTripper
	timeout time.Duration
}

func (t *timeoutRT) RoundTrip(req *http.Request) (*http.Response, error) {
	ctx, cancel := context.WithTimeout(req.Context(), t.timeout)
	resp, err := t.next.RoundTrip(req.WithContext(ctx))
	if err != nil {
		cancel()
		return nil, fmt.Errorf("timeout transport: %w", err)
	}

	resp.Body = &cancelOnClose{
		rc:     resp.Body,
		cancel: cancel,
	}
	return resp, nil
}

type cancelOnClose struct {
	rc     io.ReadCloser
	cancel context.CancelFunc
}

func (c *cancelOnClose) Read(p []byte) (int, error) {
	n, err := c.rc.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		return n, fmt.Errorf("cancel-on-close read: %w", err)
	}
	return n, err //nolint:wrapcheck // io.EOF is a sentinel that must propagate verbatim
}

func (c *cancelOnClose) Close() error {
	err := c.rc.Close()
	c.cancel()
	if err != nil {
		return fmt.Errorf("cancel-on-close: %w", err)
	}
	return nil
}

type retryRT struct {
	next http.RoundTripper
	cfg  RetryConfig
}

func (rt *retryRT) RoundTrip(req *http.Request) (*http.Response, error) {
	var resp *http.Response
	var retryAfterDelay time.Duration

	var baseDelayType retry.DelayTypeFunc
	switch rt.cfg.Backoff {
	case BackoffConstant:
		baseDelayType = retry.FixedDelay
	case BackoffExponential:
		baseDelayType = retry.BackOffDelay
	}

	retrier := retry.New(
		retry.Context(req.Context()),
		retry.Attempts(rt.cfg.Attempts),
		retry.Delay(time.Duration(rt.cfg.DelayMs)*time.Millisecond),
		retry.DelayType(func(n uint, err error, config retry.DelayContext) time.Duration {
			if retryAfterDelay > 0 {
				d := retryAfterDelay
				retryAfterDelay = 0
				return d
			}
			return baseDelayType(n, err, config)
		}),
		retry.MaxDelay(time.Duration(rt.cfg.MaxDelayMs)*time.Millisecond),
		retry.LastErrorOnly(rt.cfg.LastErrorOnly),
		retry.RetryIf(func(err error) bool {
			return !errors.Is(err, context.Canceled)
		}),
	)

	err := retrier.Do(func() error {
		clone := req.Clone(req.Context())
		if req.Body != nil && req.Body != http.NoBody {
			if req.GetBody == nil {
				return retry.Unrecoverable(errors.New("request body present without GetBody"))
			}
			body, getErr := req.GetBody()
			if getErr != nil {
				return retry.Unrecoverable(fmt.Errorf("get body: %w", getErr))
			}
			clone.Body = body
		}
		r, callErr := rt.next.RoundTrip(clone)
		if callErr != nil {
			return fmt.Errorf("round trip: %w", callErr)
		}
		if !isRetryableStatus(r.StatusCode, rt.cfg.RetryableStatuses) {
			resp = r
			return nil
		}
		if r.StatusCode == http.StatusTooManyRequests {
			retryAfterDelay = parseRetryAfter(r.Header)
		}
		_, _ = io.Copy(io.Discard, r.Body)
		_ = r.Body.Close()

		return &StatusCodeError{Code: r.StatusCode}
	})
	if err != nil {
		return nil, fmt.Errorf("retry transport: %w", err)
	}
	return resp, nil
}

// parseRetryAfter extracts the wait duration from Retry-After (seconds) or
// X-RateLimit-Reset (Unix timestapm) headers. Returns 0 if neither is presnt
func parseRetryAfter(h http.Header) time.Duration {
	if v := h.Get("Retry-After"); v != "" {
		if secs, err := strconv.Atoi(v); err == nil && secs > 0 {
			return time.Duration(secs) * time.Second
		}
	}
	if v := h.Get("X-RateLimit-Reset"); v != "" {
		if ts, err := strconv.ParseInt(v, 10, 64); err == nil {
			if d := time.Until(time.Unix(ts, 0)); d > 0 {
				return d
			}
		}
	}
	return 0
}

type cbRT struct {
	next http.RoundTripper
	cb   *gobreaker.CircuitBreaker[*http.Response]
}

func (rt *cbRT) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := rt.cb.Execute(func() (*http.Response, error) {
		r, callErr := rt.next.RoundTrip(req)
		if callErr != nil {
			return nil, fmt.Errorf("round trip: %w", callErr)
		}
		return r, nil
	})
	if err != nil {
		return nil, fmt.Errorf("circuit breaker: %w", err)
	}
	return resp, nil
}

func newBreaker(cfg CircuitBreakerConfig) *gobreaker.CircuitBreaker[*http.Response] {
	settings := gobreaker.Settings{
		Name:        cfg.Name,
		MaxRequests: cfg.HalfOpenMaxCalls,
		Interval:    time.Duration(cfg.SlidingWindowMs) * time.Millisecond,
		Timeout:     time.Duration(cfg.OpenStateTimeoutMs) * time.Millisecond,
		ReadyToTrip: func(counts gobreaker.Counts) bool {
			if counts.Requests < cfg.MinimumCalls {
				return false
			}
			rate := float64(counts.TotalFailures) / float64(counts.Requests)
			return rate >= cfg.FailureRateThreshold
		},
		IsSuccessful: func(err error) bool {
			if err == nil || errors.Is(err, context.Canceled) {
				return true
			}

			var sce *StatusCodeError
			return errors.As(err, &sce) && sce.Code == http.StatusTooManyRequests
		},
	}

	return gobreaker.NewCircuitBreaker[*http.Response](settings) //nolint:bodyclose // false positive: NewCircuitBreaker does not produce an HTTP response
}

func NewHTTPClient(cfg Config, base http.RoundTripper) (*http.Client, error) {
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("config validate: %w", err)
	}

	if base == nil {
		base = http.DefaultTransport
	}

	var rt http.RoundTripper = &timeoutRT{
		next:    base,
		timeout: time.Duration(cfg.TimeoutMs) * time.Millisecond,
	}

	rt = &retryRT{
		next: rt,
		cfg:  cfg.Retry,
	}
	if cfg.CircuitBreaker.Enabled {
		rt = &cbRT{
			next: rt,
			cb:   newBreaker(cfg.CircuitBreaker), //nolint:bodyclose // false positive on generic *http.Response type param
		}
	}

	return &http.Client{
		Transport: rt,
		Timeout:   0,
	}, nil
}
