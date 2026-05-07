package handlers

import (
	"context"
	"errors"
	"fmt"
	"strings"

	telegram "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram"
)

type HelpHandler struct {
	registry *telegram.CommandRegistry
}

func NewHelpHandler(registry *telegram.CommandRegistry) (*HelpHandler, error) {
	if registry == nil {
		return nil, errors.New("command registry is nil")
	}

	return &HelpHandler{registry: registry}, nil
}

func (h *HelpHandler) Handle(_ context.Context, im telegram.IncomingMessage) (telegram.OutgoingMessage, error) {
	commands := h.registry.ListCommands()
	if len(commands) == 0 {
		return telegram.OutgoingMessage{}, telegram.ErrCommandRegistryEmpty
	}

	builder := strings.Builder{}
	for _, command := range commands {
		fmt.Fprintf(&builder, "%s - %s\n", command.Type.Sprint(), command.Spec.Description)
	}

	return telegram.OutgoingMessage{
		ChatID: im.ChatID,
		Text:   builder.String(),
	}, nil
}
