package httpin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/command"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts"
)

const updatesPath = "/updates"

type NotifyLinkUpdateUseCase interface {
	Handle(ctx context.Context, cmd command.NotifyLinkUpdateCommand) error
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

	var req contracts.LinkUpdateEvent

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&req); err != nil {
		h.writeBadRequest(w, fmt.Sprintf("decode request body: %v", err))
		return
	}

	req.Normalize()

	if err := req.Validate(); err != nil {
		h.writeBadRequest(w, err.Error())
		return
	}

	if err := h.useCase.Handle(r.Context(), contracts.EventToNotifyLinkUpdateCommand(req)); err != nil {
		h.logger.Error("notify link update failed", slog.String("error", err.Error()))
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)

		return
	}

	w.WriteHeader(http.StatusOK)
}

func (h *UpdatesHandler) writeBadRequest(w http.ResponseWriter, description string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)

	_ = json.NewEncoder(w).Encode(APIErrorResponse{
		Description: description,
		Code:        "bad_request",
	})
}
