package middleware_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	httpmiddleware "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/in/http/middleware"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/in/http/middleware/mocks"
)

func TestCacheListLinksResponse(t *testing.T) {
	t.Parallel()

	const (
		chatID      = int64(42)
		storedBody  = `{"links":[],"size":0}`
		expectedKey = "links:{42}:response:/links?tag=go"
		cachedBody  = `{"cached":true}`
	)

	tests := []struct {
		name             string
		target           string
		configureCache   func(cache *mocks.ResponseCache)
		next             http.Handler
		wantStatus       int
		wantBody         string
		wantNextCalled   bool
		wantHeaderWrites int
	}{
		{
			name:   "miss stores response using request uri key",
			target: "/links?tag=go",
			configureCache: func(cache *mocks.ResponseCache) {
				cache.EXPECT().
					Get(mock.Anything, expectedKey).
					Return(nil, false, nil)
				cache.EXPECT().
					Set(
						mock.Anything,
						chatID,
						expectedKey,
						mock.MatchedBy(func(body []byte) bool {
							return string(body) == storedBody
						}),
					).
					Run(func(_ context.Context, _ int64, _ string, body []byte) {
						body[0] = 'X'
					}).
					Return(nil)
			},
			next: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusOK)
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(storedBody))
			}),
			wantStatus:       http.StatusOK,
			wantBody:         storedBody,
			wantNextCalled:   true,
			wantHeaderWrites: 1,
		},
		{
			name:   "hit writes cached response and skips next",
			target: "/links?tag=go",
			configureCache: func(cache *mocks.ResponseCache) {
				cache.EXPECT().
					Get(mock.Anything, expectedKey).
					Return([]byte(cachedBody), true, nil)
			},
			next:             http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}),
			wantStatus:       http.StatusOK,
			wantBody:         cachedBody,
			wantNextCalled:   false,
			wantHeaderWrites: 1,
		},
		{
			name:           "non list links request bypasses cache",
			target:         "/health",
			configureCache: func(*mocks.ResponseCache) {},
			next: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusAccepted)
				_, _ = w.Write([]byte("ok"))
			}),
			wantStatus:       http.StatusAccepted,
			wantBody:         "ok",
			wantNextCalled:   true,
			wantHeaderWrites: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cache := mocks.NewResponseCache(t)

			tt.configureCache(cache)

			nextCalled := false
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				nextCalled = true

				tt.next.ServeHTTP(w, r)
			})

			req := httptest.NewRequest(http.MethodGet, tt.target, http.NoBody)
			req.Header.Set("Tg-Chat-Id", "42")

			recorder := newCountingResponseWriter()

			httpmiddleware.CacheListLinksResponse(
				cache,
				slog.New(slog.NewTextHandler(io.Discard, nil)),
			)(next).ServeHTTP(recorder, req)

			require.Equal(t, tt.wantStatus, recorder.Code)
			assert.Equal(t, tt.wantBody, recorder.Body.String())
			assert.Equal(t, tt.wantNextCalled, nextCalled)
			assert.Equal(t, tt.wantHeaderWrites, recorder.headerWrites)
		})
	}
}

type countingResponseWriter struct {
	*httptest.ResponseRecorder
	headerWrites int
}

func newCountingResponseWriter() *countingResponseWriter {
	return &countingResponseWriter{
		ResponseRecorder: httptest.NewRecorder(),
	}
}

func (w *countingResponseWriter) WriteHeader(statusCode int) {
	w.headerWrites++
	w.ResponseRecorder.WriteHeader(statusCode)
}
