package middleware

import (
	"net/http"
	"strings"
	"time"

	scrappermetrics "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/metrics"
)

func RecordHTTPMetrics(m *scrappermetrics.Metrics) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/metrics" || r.URL.Path == "/health" {
				next.ServeHTTP(w, r)
				return
			}

			m.APIRequests.WithLabelValues("http").Inc()

			start := time.Now()
			next.ServeHTTP(w, r)

			m.RequestDurationMs.WithLabelValues("api", pathToScopeType(r.URL.Path)).
				Observe(float64(time.Since(start).Milliseconds()))
		})
	}
}

// pathToScopeType converts /tg-chat/{id} → tg_chat, /links → links, etc
func pathToScopeType(path string) string {
	cleaned := strings.Trim(path, "/")
	if cleaned == "" {
		return "root"
	}

	seg, _, _ := strings.Cut(cleaned, "/")

	return strings.ReplaceAll(strings.ToLower(seg), "-", "_")
}
