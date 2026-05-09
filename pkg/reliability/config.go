package reliability

import (
	"errors"
	"fmt"
)

type Config struct {
	TimeoutMs      int                  `mapstructure:"timeout_ms"`
	Retry          RetryConfig          `mapstructure:"retry"`
	CircuitBreaker CircuitBreakerConfig `mapstructure:"circuit_breaker"`
}

type RetryConfig struct {
	Attempts          uint   `mapstructure:"attempts"`
	DelayMs           uint   `mapstructure:"delay_ms"`
	Backoff           string `mapstructure:"backoff"` // "constant" | "exponential"
	MaxDelayMs        int    `mapstructure:"max_delay_ms"`
	RetryableStatuses []int  `mapstructure:"retryable_statuses"`
	LastErrorOnly     bool   `mapstructure:"last_error_only"`
}

const (
	BackoffConstant    = "constant"
	BackoffExponential = "exponential"
)

type CircuitBreakerConfig struct {
	Enabled              bool    `mapstructure:"enabled"`
	Name                 string  `mapstructure:"name"`
	SlidingWindowSize    uint    `mapstructure:"sliding_window_size"`
	MinimumCalls         uint32  `mapstructure:"minimum_calls"`
	FailureRateThreshold float64 `mapstructure:"failure_rate_threshold"`
	OpenStateTimeoutMs   int     `mapstructure:"open_state_timeout_ms"`
	HalfOpenMaxCalls     uint32  `mapstructure:"half_open_max_calls"`
}

func (c Config) Validate() error {
	if c.TimeoutMs <= 0 {
		return errors.New("reliability: timeout_ms must be > 0")
	}
	if err := c.Retry.Validate(); err != nil {
		return fmt.Errorf("reliability.retry: %w", err)
	}
	if err := c.CircuitBreaker.Validate(); err != nil {
		return fmt.Errorf("reliability.circuit_breaker: %w", err)
	}
	return nil
}

func (c RetryConfig) Validate() error {
	if c.Attempts < 1 {
		return errors.New("attempts must be >= 1")
	}
	switch c.Backoff {
	case BackoffConstant:
	case BackoffExponential:
		if c.MaxDelayMs <= int(c.DelayMs) {
			return errors.New("max_delay_ms must be > delay_ms when backoff=exponential")
		}
	default:
		return fmt.Errorf("backoff must be one of [%q, %q], got %q", BackoffConstant, BackoffExponential, c.Backoff)
	}
	for _, code := range c.RetryableStatuses {
		if code < 100 || code > 599 {
			return fmt.Errorf("retryable_statuses contains invalid code %d", code)
		}
	}
	return nil
}

func (c CircuitBreakerConfig) Validate() error {
	if !c.Enabled {
		return nil
	}
	if c.Name == "" {
		return errors.New("name must be set when enabled")
	}
	if c.SlidingWindowSize == 0 {
		return errors.New("sliding_window_size must be > 0")
	}
	if c.OpenStateTimeoutMs <= 0 {
		return errors.New("open_state_timeout_ms must be > 0")
	}
	if c.FailureRateThreshold <= 0 || c.FailureRateThreshold > 1 {
		return errors.New("failure_rate_threshold must be in (0, 1]")
	}
	if c.MinimumCalls < 1 {
		return errors.New("minimum_calls must be >= 1")
	}
	if c.HalfOpenMaxCalls < 1 {
		return errors.New("half_open_max_calls must be >= 1")
	}
	return nil
}
