package httpin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/command"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

const updatesPath = "/updates"

type NotifyLinkUpdateUseCase interface {
	Handle(ctx context.Context, cmd command.NotifyLinkUpdateCommand) error
}

type LinkUpdateRequest struct {
	LinkID    int64   `json:"linkId"`
	LinkURL   string  `json:"linkUrl"`
	Message   string  `json:"message"`
	TgChatIDs []int64 `json:"tgChatIds"`
}

type APIErrorResponse struct {
	Description string `json:"description"`
	Code        string `json:"code,omitempty"`
}

type UpdatesHandler struct {
	logger  *slog.Logger
	useCase NotifyLinkUpdateUseCase
}

func NewUpdatesHandler(logger *slog.Logger, useCase NotifyLinkUpdateUseCase) (*UpdatesHandler, error) {
	if logger == nil {
		return nil, errors.New("logger is nil")
	}

	if useCase == nil {
		return nil, errors.New("notify link update use case is nil")
	}

	return &UpdatesHandler{
		logger:  logger,
		useCase: useCase,
	}, nil
}

func (h *UpdatesHandler) Register(mux *http.ServeMux) error {
	if mux == nil {
		return errors.New("serve mux is nil")
	}

	mux.Handle(updatesPath, h)

	return nil
}

func (h *UpdatesHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	var req LinkUpdateRequest

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&req); err != nil {
		h.writeBadRequest(w, fmt.Sprintf("decode request body: %v", err))
		return
	}

	if err := validateLinkUpdateRequest(req); err != nil {
		h.writeBadRequest(w, err.Error())
		return
	}

	cmd := command.NotifyLinkUpdateCommand{
		Message: strings.TrimSpace(req.Message),
		ChatIDs: toDomainChatIDs(req.TgChatIDs),
	}

	if err := h.useCase.Handle(r.Context(), cmd); err != nil {
		h.logger.Error("notify link update failed", slog.String("error", err.Error()))
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)

		return
	}

	w.WriteHeader(http.StatusOK)
}

func validateLinkUpdateRequest(req LinkUpdateRequest) error {
	rawURL := strings.TrimSpace(req.LinkURL)
	if rawURL == "" {
		return errors.New("linkUrl is required")
	}

	if _, err := url.ParseRequestURI(rawURL); err != nil {
		return fmt.Errorf("linkUrl is invalid: %w", err)
	}

	if strings.TrimSpace(req.Message) == "" {
		return errors.New("message is required")
	}

	if len(req.TgChatIDs) == 0 {
		return errors.New("tgChatIds is required")
	}

	return nil
}

func toDomainChatIDs(chatIDs []int64) []domain.ChatID {
	mapped := make([]domain.ChatID, 0, len(chatIDs))
	for _, chatID := range chatIDs {
		mapped = append(mapped, domain.ChatID(chatID))
	}

	return mapped
}

func (h *UpdatesHandler) writeBadRequest(w http.ResponseWriter, description string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)

	_ = json.NewEncoder(w).Encode(APIErrorResponse{
		Description: description,
		Code:        "bad_request",
	})
}
