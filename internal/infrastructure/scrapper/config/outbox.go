package config

import (
	"errors"
	"time"
)

const (
	DefaultOutboxPollIntervalMs   = 200
	DefaultOutboxBatchSize        = 100
	DefaultOutboxPublishBatchSize = 50
	DefaultOutboxWorkers          = 4
	DefaultOutboxReserveTTLSec    = 30
	DefaultOutboxMaxAttempts      = 10
	DefaultOutboxInitialBackoffMs = 100
	DefaultOutboxMaxBackoffMs     = 2000
)

type OutboxConfig struct {
	PollIntervalMs   int    `mapstructure:"poll_interval_ms"`
	BatchSize        uint64 `mapstructure:"batch_size"`
	PublishBatchSize uint64 `mapstructure:"publish_batch_size"`
	Workers          int    `mapstructure:"workers"`
	ReserveTTLSec    int    `mapstructure:"reserve_ttl_sec"`
	MaxAttempts      int    `mapstructure:"max_attempts"`
	InitialBackoffMs int    `mapstructure:"initial_backoff_ms"`
	MaxBackoffMs     int    `mapstructure:"max_backoff_ms"`
}

type OutboxRunnerConfig struct {
	PollInterval     time.Duration
	BatchSize        uint64
	PublishBatchSize uint64
	Workers          int
	ReserveTTL       time.Duration
	MaxAttempts      int
	InitialBackoff   time.Duration
	MaxBackoff       time.Duration
}

func (c OutboxConfig) RunnerConfig() OutboxRunnerConfig {
	return OutboxRunnerConfig{
		PollInterval:     time.Duration(c.PollIntervalMs) * time.Millisecond,
		BatchSize:        c.BatchSize,
		PublishBatchSize: c.PublishBatchSize,
		Workers:          c.Workers,
		ReserveTTL:       time.Duration(c.ReserveTTLSec) * time.Second,
		MaxAttempts:      c.MaxAttempts,
		InitialBackoff:   time.Duration(c.InitialBackoffMs) * time.Millisecond,
		MaxBackoff:       time.Duration(c.MaxBackoffMs) * time.Millisecond,
	}
}

func (c OutboxConfig) validate() error {
	if c.PollIntervalMs <= 0 {
		return errors.New("scheduler.outbox.poll_interval_ms must be greater than zero")
	}

	if c.BatchSize == 0 {
		return errors.New("scheduler.outbox.batch_size must be greater than zero")
	}

	if c.PublishBatchSize == 0 {
		return errors.New("scheduler.outbox.publish_batch_size must be greater than zero")
	}

	if c.Workers <= 0 {
		return errors.New("scheduler.outbox.workers must be greater than zero")
	}

	if c.ReserveTTLSec <= 0 {
		return errors.New("scheduler.outbox.reserve_ttl_sec must be greater than zero")
	}

	if c.MaxAttempts <= 0 {
		return errors.New("scheduler.outbox.max_attempts must be greater than zero")
	}

	if c.InitialBackoffMs <= 0 {
		return errors.New("scheduler.outbox.initial_backoff_ms must be greater than zero")
	}

	if c.MaxBackoffMs <= 0 {
		return errors.New("scheduler.outbox.max_backoff_ms must be greater than zero")
	}

	if c.MaxBackoffMs < c.InitialBackoffMs {
		return errors.New("scheduler.outbox.max_backoff_ms must be greater than or equal to initial_backoff_ms")
	}

	return nil
}
