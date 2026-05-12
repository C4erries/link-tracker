package httpin

import (
	"context"
	"log/slog"

	httpmiddleware "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/in/http/middleware"
)

type ResponseCache interface {
	Get(ctx context.Context, key string) ([]byte, bool, error)
	Set(ctx context.Context, chatID int64, key string, body []byte) error
	Delete(ctx context.Context, chatID int64) error
}

func (h *Server) middlewares() []MiddlewareFunc {
	if h.responseCache == nil {
		return nil
	}

	return []MiddlewareFunc{
		httpmiddleware.CacheListLinksResponse(h.responseCache, h.logger),
	}
}

func (h *Server) invalidateLinksCache(ctx context.Context, chatID int64) {
	if h.responseCache == nil {
		return
	}

	if err := h.responseCache.Delete(ctx, chatID); err != nil {
		h.logger.Warn(
			"invalidate links response cache failed",
			slog.Int64("chat_id", chatID),
			slog.String("error", err.Error()),
		)
	}
}
