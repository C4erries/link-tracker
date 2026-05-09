package config

import (
	"errors"
	nethttp "net/http"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/pkg/reliability"
)

const (
	DefaultReliabilityTimeoutMs            = 3000
	DefaultReliabilityRetryAttempts        = 3
	DefaultReliabilityRetryDelayMs         = 200
	DefaultReliabilityRetryBackoff         = reliability.BackoffConstant
	DefaultReliabilityRetryMaxDelayMs      = 2000
	DefaultReliabilityCBEnabled            = true
	DefaultReliabilityCBName               = "scrapper"
	DefaultReliabilityCBSlidingWindowSize  = 20_000
	DefaultReliabilityCBMinimumCalls       = 10
	DefaultReliabilityCBFailureRate        = 0.5
	DefaultReliabilityCBOpenStateTimeoutMs = 10_000
	DefaultReliabilityCBHalfOpenMaxCalls   = 3

	DefaultRateLimitEnabled           = true
	DefaultRateLimitRPS               = 50
	DefaultRateLimitBurst             = 100
	DefaultRateLimitPerIPTTLSec       = 600
	DefaultRateLimitTrustForwardedFor = false
)

func DefaultReliabilityRetryStatuses() []int {
	return []int{
		nethttp.StatusTooManyRequests,
		nethttp.StatusBadGateway,
		nethttp.StatusServiceUnavailable,
		nethttp.StatusGatewayTimeout,
	}
}

type RateLimitConfig struct {
	Enabled           bool    `mapstructure:"enabled"`
	RPS               float64 `mapstructure:"rps"`
	Burst             int     `mapstructure:"burst"`
	PerIPTTLSec       int     `mapstructure:"per_ip_ttl_sec"`
	TrustForwardedFor bool    `mapstructure:"trust_forwarded_for"`
}

func (c *RateLimitConfig) Validate() error {
	if !c.Enabled {
		return nil
	}
	if c.RPS <= 0 {
		return errors.New("http.rate_limit.rps must be greater than zero")
	}
	if c.Burst <= 0 {
		return errors.New("http.rate_limit.burst must be greater than zero")
	}
	if c.PerIPTTLSec <= 0 {
		return errors.New("http.rate_limit.per_ip_ttl_sec must be greater than zero")
	}
	return nil
}
