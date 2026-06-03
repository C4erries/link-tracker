package middleware

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	scrappermetrics "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/metrics"
)

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func RecordHTTPMetrics(m *scrappermetrics.Metrics) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/metrics" || r.URL.Path == "/health" {
				next.ServeHTTP(w, r)
				return
			}

			m.APIRequests.WithLabelValues("http").Inc()

			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			start := time.Now()

			next.ServeHTTP(rec, r)

			elapsedMs := float64(time.Since(start).Milliseconds())
			scopeType := pathToScopeType(r.URL.Path)
			m.RequestDurationMs.WithLabelValues("api", scopeType).Observe(elapsedMs)
		})
	}
}

// pathToScopeType converts /tg-chat/{id} → tg_chat, /links → links, etc
func pathToScopeType(path string) string {
	cleaned := strings.Trim(path, "/")
	if cleaned == "" {
		return "root"
	}

	seg := strings.SplitN(cleaned, "/", 2)[0]

	return strings.ReplaceAll(strings.ToLower(seg), "-", "_")
}

func (r *statusRecorder) StatusCode() string {
	return strconv.Itoa(r.status)
}
