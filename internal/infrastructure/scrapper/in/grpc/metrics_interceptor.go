package grpcin

import (
	"context"
	"strings"
	"time"
	"unicode"

	"google.golang.org/grpc"

	scrappermetrics "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/metrics"
)

func MetricsUnaryInterceptor(m *scrappermetrics.Metrics) grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		req any,
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (any, error) {
		m.APIRequests.WithLabelValues("grpc").Inc()

		start := time.Now()
		resp, err := handler(ctx, req)
		elapsedMs := float64(time.Since(start).Milliseconds())

		m.RequestDurationMs.WithLabelValues("api", grpcMethodToScopeType(info.FullMethod)).Observe(elapsedMs)

		return resp, err
	}
}

// grpcMethodToScopeType converts /pkg.Service/MethodName → method_name
func grpcMethodToScopeType(fullMethod string) string {
	parts := strings.Split(fullMethod, "/")
	if len(parts) == 0 {
		return "unknown"
	}

	return camelToSnake(parts[len(parts)-1])
}

func camelToSnake(s string) string {
	var b strings.Builder

	for i, r := range s {
		if unicode.IsUpper(r) && i > 0 {
			b.WriteByte('_')
		}

		b.WriteRune(unicode.ToLower(r))
	}

	return b.String()
}
