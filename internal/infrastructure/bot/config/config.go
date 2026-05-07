package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
)

type Config struct {
	Token          string
	PollTimeoutSec int
}

const (
	DefaultPollTimeoutSec = 60
)

func LoadFromEnv() (Config, error) {
	token := os.Getenv("APP_TELEGRAM_TOKEN")
	if token == "" {
		return Config{}, errors.New("app_telegram_token env is empty")
	}

	timeoutStr := os.Getenv("APP_POLL_TIMEOUT_SEC")
	if timeoutStr == "" {
		return Config{Token: token, PollTimeoutSec: DefaultPollTimeoutSec}, nil
	}

	timeout, err := strconv.Atoi(timeoutStr)
	if err != nil {
		return Config{}, fmt.Errorf("failed to parse timeout: %w", err)
	}

	return Config{Token: token, PollTimeoutSec: timeout}, nil
}
