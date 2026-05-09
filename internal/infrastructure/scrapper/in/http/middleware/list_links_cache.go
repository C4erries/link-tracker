package middleware

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
)

const listLinksPath = "/links"

type ResponseCache interface {
	Get(ctx context.Context, key string) ([]byte, bool, error)
	Set(ctx context.Context, chatID int64, key string, body []byte) error
}

func CacheListLinksResponse(
	cache ResponseCache,
	logger *slog.Logger,
) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != listLinksPath {
				next.ServeHTTP(w, r)

				return
			}

			chatID := r.Header.Get("Tg-Chat-Id")
			if chatID == "" {
				next.ServeHTTP(w, r)

				return
			}

			parsedChatID, err := strconv.ParseInt(chatID, 10, 64)
			if err != nil {
				next.ServeHTTP(w, r)

				return
			}

			key := cacheKey(parsedChatID, r.URL.RequestURI())

			body, ok, err := cache.Get(r.Context(), key)
			if err != nil {
				logger.Warn(
					"get links response cache failed",
					slog.Int64("chat_id", parsedChatID),
					slog.String("error", err.Error()),
				)
				next.ServeHTTP(w, r)

				return
			}

			if ok {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				//nolint:gosec // cached body is produced by our own JSON handler and stored verbatim
				_, _ = w.Write(body)

				return
			}

			recorder := newResponseRecorder(w)
			next.ServeHTTP(recorder, r)

			if recorder.statusCode != http.StatusOK {
				return
			}

			body = bytes.Clone(recorder.body.Bytes())
			if err = cache.Set(r.Context(), parsedChatID, key, body); err != nil {
				logger.Warn(
					"set links response cache failed",
					slog.Int64("chat_id", parsedChatID),
					slog.String("error", err.Error()),
				)
			}
		})
	}
}

func cacheKey(chatID int64, requestURI string) string {
	return fmt.Sprintf("links:{%d}:response:%s", chatID, requestURI)
}

type responseRecorder struct {
	http.ResponseWriter
	body       bytes.Buffer
	statusCode int
	wrote      bool
}

func newResponseRecorder(w http.ResponseWriter) *responseRecorder {
	return &responseRecorder{
		ResponseWriter: w,
		statusCode:     http.StatusOK,
	}
}

func (r *responseRecorder) WriteHeader(statusCode int) {
	if r.wrote {
		return
	}

	r.wrote = true
	r.statusCode = statusCode
	r.ResponseWriter.WriteHeader(statusCode)
}

func (r *responseRecorder) Write(body []byte) (int, error) {
	if !r.wrote {
		r.WriteHeader(http.StatusOK)
	}

	if _, err := r.body.Write(body); err != nil {
		return 0, fmt.Errorf("buffer write: %w", err)
	}

	n, err := r.ResponseWriter.Write(body)
	if err != nil {
		return n, fmt.Errorf("response write: %w", err)
	}

	return n, nil
}
