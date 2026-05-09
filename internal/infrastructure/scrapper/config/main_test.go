package config_test

import (
	"os"
	"strings"
	"testing"
)

// TestMain clears APP_SCRAPPER_* env vars leaked by Makefile's `include .env; export`
// so subtests start with a clean environment regardless of how the suite is invoked.
func TestMain(m *testing.M) {
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(k, "APP_SCRAPPER_") {
			_ = os.Unsetenv(k)
		}
	}
	os.Exit(m.Run())
}
