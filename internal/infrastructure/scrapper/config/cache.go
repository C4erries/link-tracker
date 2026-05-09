package config

import (
	"errors"
	"strings"
)

const (
	DefaultCacheEnabled           = false
	DefaultClientSideCacheEnabled = false
)

type CacheConfig struct {
	Enabled bool              `mapstructure:"enabled"`
	Valkey  ValkeyCacheConfig `mapstructure:"valkey"`
}

type ValkeyCacheConfig struct {
	Addrs []string `mapstructure:"addrs"`
	// Password is loaded from config/env and never serialized by this type.
	// #nosec G117
	Password   string                 `mapstructure:"password"`
	TTLSec     int                    `mapstructure:"ttl_sec"`
	ClientSide ValkeyClientSideConfig `mapstructure:"client_side"`
}

type ValkeyClientSideConfig struct {
	Enabled bool `mapstructure:"enabled"`
	TTLSec  int  `mapstructure:"ttl_sec"`
}

func (c *CacheConfig) normalize() {
	c.Valkey.Addrs = normalizeStrings(c.Valkey.Addrs)
	c.Valkey.Password = strings.TrimSpace(c.Valkey.Password)
}

func (c *CacheConfig) validate() error {
	if !c.Enabled {
		return nil
	}

	if len(c.Valkey.Addrs) == 0 {
		return errors.New("cache.valkey.addrs is required")
	}

	if c.Valkey.TTLSec <= 0 {
		return errors.New("cache.valkey.ttl_sec must be greater than zero")
	}

	if c.Valkey.ClientSide.Enabled && c.Valkey.ClientSide.TTLSec <= 0 {
		return errors.New("cache.valkey.client_side.ttl_sec must be greater than zero")
	}

	return nil
}
