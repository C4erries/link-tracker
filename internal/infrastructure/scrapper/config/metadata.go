package config

import (
	"errors"
	"strings"
)

const DefaultMetadataTimeoutSec = 3

type MetadataConfig struct {
	TimeoutSec    int                  `mapstructure:"timeout_sec"`
	GitHub        GitHubMetadataConfig `mapstructure:"github"`
	StackOverflow StackOverflowConfig  `mapstructure:"stackoverflow"`
}

type GitHubMetadataConfig struct {
	BaseURL string `mapstructure:"base_url"`
	Token   string `mapstructure:"token"`
}

type StackOverflowConfig struct {
	BaseURL string `mapstructure:"base_url"`
}

func (c *MetadataConfig) normalize() {
	c.GitHub.BaseURL = strings.TrimSpace(c.GitHub.BaseURL)
	c.GitHub.Token = strings.TrimSpace(c.GitHub.Token)
	c.StackOverflow.BaseURL = strings.TrimSpace(c.StackOverflow.BaseURL)
}

func (c *MetadataConfig) validate() error {
	if c.TimeoutSec <= 0 {
		return errors.New("metadata.timeout_sec must be greater than zero")
	}

	return nil
}
