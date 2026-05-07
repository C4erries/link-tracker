package scrapperhttp_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	scrapperhttp "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/out/scrapper/http"
)

func TestHealthCheckerCheck(t *testing.T) {
	t.Parallel()

	t.Run("healthy", func(t *testing.T) {
		t.Parallel()

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodGet, r.Method)
			assert.Equal(t, "/health", r.URL.Path)
			w.WriteHeader(http.StatusOK)
		}))
		defer server.Close()

		checker, err := scrapperhttp.NewHealthChecker(server.URL, time.Second)
		require.NoError(t, err)

		err = checker.Check(context.Background())
		require.NoError(t, err)
	})

	t.Run("unexpected status", func(t *testing.T) {
		t.Parallel()

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		defer server.Close()

		checker, err := scrapperhttp.NewHealthChecker(server.URL, time.Second)
		require.NoError(t, err)

		err = checker.Check(context.Background())
		require.Error(t, err)
		assert.ErrorIs(t, err, scrapperhttp.ErrHealthUnexpectedStatus)
	})
}
