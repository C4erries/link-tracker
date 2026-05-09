package scrapperhttp

import (
	"context"
	"errors"
	"fmt"
	nethttp "net/http"
	"strings"
	"time"
)

const defaultHealthCheckTimeout = 5 * time.Second

var ErrHealthUnexpectedStatus = errors.New("scrapper health unexpected status code")

type HealthChecker struct {
	baseURL string
	client  HTTPClient
}

func NewHealthChecker(baseURL string, timeout time.Duration) (*HealthChecker, error) {
	if timeout <= 0 {
		timeout = defaultHealthCheckTimeout
	}

	return NewHealthCheckerWithHTTPClient(baseURL, &nethttp.Client{Timeout: timeout})
}

func NewHealthCheckerWithHTTPClient(baseURL string, httpClient HTTPClient) (*HealthChecker, error) {
	if httpClient == nil {
		return nil, ErrHTTPClientNil
	}

	normalizedBaseURL, err := normalizeBaseURL(baseURL)
	if err != nil {
		return nil, err
	}

	return &HealthChecker{
		baseURL: strings.TrimRight(normalizedBaseURL, "/"),
		client:  httpClient,
	}, nil
}

func (h *HealthChecker) Check(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}

	request, err := nethttp.NewRequestWithContext(ctx, nethttp.MethodGet, h.baseURL+"/health", nethttp.NoBody)
	if err != nil {
		return fmt.Errorf("create health request: %w", err)
	}

	response, err := h.client.Do(request)
	if err != nil {
		return fmt.Errorf("get /health: %w", err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != nethttp.StatusOK {
		return fmt.Errorf("%w: status=%d", ErrHealthUnexpectedStatus, response.StatusCode)
	}

	return nil
}
