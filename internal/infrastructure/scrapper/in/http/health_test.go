package httpin_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	httpin "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/in/http"
)

func TestRegisterHealthRoute(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	err := httpin.RegisterHealthRoute(mux)
	require.NoError(t, err)

	t.Run("get", func(t *testing.T) {
		t.Parallel()

		request := httptest.NewRequest(http.MethodGet, "/health", http.NoBody)
		recorder := httptest.NewRecorder()

		mux.ServeHTTP(recorder, request)

		assert.Equal(t, http.StatusOK, recorder.Code)
		assert.Contains(t, recorder.Body.String(), `"status":"ok"`)
	})

	t.Run("method not allowed", func(t *testing.T) {
		t.Parallel()

		request := httptest.NewRequest(http.MethodPost, "/health", http.NoBody)
		recorder := httptest.NewRecorder()

		mux.ServeHTTP(recorder, request)

		assert.Equal(t, http.StatusMethodNotAllowed, recorder.Code)
	})
}
