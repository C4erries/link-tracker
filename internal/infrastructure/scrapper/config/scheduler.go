package config

import "errors"

const (
	DefaultCheckIntervalSec = 60
	DefaultBatchSize        = 500
	DefaultWorkers          = 4
)

type SchedulerConfig struct {
	CheckIntervalSec int          `mapstructure:"check_interval_sec"`
	BatchSize        int          `mapstructure:"batch_size"`
	Workers          int          `mapstructure:"workers"`
	Outbox           OutboxConfig `mapstructure:"outbox"`
}

func (c *SchedulerConfig) validate() error {
	if c.CheckIntervalSec <= 0 {
		return errors.New("scheduler.check_interval_sec must be greater than zero")
	}

	if c.BatchSize < 50 || c.BatchSize > 500 {
		return errors.New("scheduler.batch_size must be between 50 and 500")
	}

	if c.Workers <= 0 {
		return errors.New("scheduler.workers must be greater than zero")
	}

	return nil
}
