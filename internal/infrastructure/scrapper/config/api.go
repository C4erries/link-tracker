package config

import (
	"errors"
	"fmt"
	"strings"
)

const (
	DefaultHTTPAddr     = ":8081"
	DefaultGRPCAddr     = ":8091"
	DefaultAPITransport = TransportHTTP
)

const (
	TransportHTTP   = "http"
	TransportGRPC   = "grpc"
	TransportKafka  = "kafka"
	TransportOutbox = "outbox"
)

type APIConfig struct {
	Transport string `mapstructure:"transport"`
}

type HTTPConfig struct {
	Addr      string          `mapstructure:"addr"`
	RateLimit RateLimitConfig `mapstructure:"rate_limit"`
}

type GRPCConfig struct {
	Addr string `mapstructure:"addr"`
}

func (c *APIConfig) normalize() {
	c.Transport = strings.ToLower(strings.TrimSpace(c.Transport))
}

func (c *HTTPConfig) normalize() {
	c.Addr = strings.TrimSpace(c.Addr)
}

func (c *GRPCConfig) normalize() {
	c.Addr = strings.TrimSpace(c.Addr)
}

func (c *Config) validateIncomingAPI() error {
	switch c.API.Transport {
	case TransportHTTP:
		if c.HTTP.Addr == "" {
			return errors.New("http.addr is required")
		}
	case TransportGRPC:
		if c.GRPC.Addr == "" {
			return errors.New("grpc.addr is required")
		}
	default:
		return fmt.Errorf("api.transport must be either %q or %q", TransportHTTP, TransportGRPC)
	}

	return nil
}
