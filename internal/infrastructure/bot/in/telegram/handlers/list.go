package handlers

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/query"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	telegram "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram"
)

const (
	listEmptyResponseText  = "Нет отслеживаемых ссылок."
	listHeaderResponseText = "Отслеживаемые ссылки:"
)

var ErrListTrackedLinksQueryNil = errors.New("list tracked links query is nil")

type ListTrackedLinksQuery interface {
	Handle(ctx context.Context, chatID domain.ChatID, tagPtr *string) (query.ListTrackedLinksResult, error)
}

type ListHandler struct {
	listTrackedLinksQuery ListTrackedLinksQuery
}

func NewListHandler(listTrackedLinksQuery ListTrackedLinksQuery) (*ListHandler, error) {
	if listTrackedLinksQuery == nil {
		return nil, ErrListTrackedLinksQueryNil
	}

	return &ListHandler{
		listTrackedLinksQuery: listTrackedLinksQuery,
	}, nil
}

func (h *ListHandler) Handle(ctx context.Context, im telegram.IncomingMessage) (telegram.OutgoingMessage, error) {
	tagPtr := parseListTag(im.Text)

	result, err := h.listTrackedLinksQuery.Handle(ctx, domain.ChatID(im.ChatID), tagPtr)
	if err != nil {
		if errors.Is(err, ports.ErrChatNotFound) {
			return telegram.OutgoingMessage{
				ChatID: im.ChatID,
				Text:   chatNotRegisteredResponseText,
			}, nil
		}

		return telegram.OutgoingMessage{}, fmt.Errorf("list tracked links: %w", err)
	}

	if len(result.Links) == 0 {
		return telegram.OutgoingMessage{
			ChatID: im.ChatID,
			Text:   listEmptyResponseText,
		}, nil
	}

	builder := strings.Builder{}
	builder.WriteString(listHeaderResponseText)
	builder.WriteString("\n")

	for i, link := range result.Links {
		fmt.Fprintf(&builder, "%d. %s\n", i+1, link.URL)
	}

	return telegram.OutgoingMessage{
		ChatID: im.ChatID,
		Text:   strings.TrimSpace(builder.String()),
	}, nil
}

func parseListTag(messageText string) *string {
	const minFieldsWithArg = 2 // command + argument

	fields := strings.Fields(strings.TrimSpace(messageText))
	if len(fields) < minFieldsWithArg {
		return nil
	}

	tag := strings.TrimSpace(fields[1])
	if tag == "" {
		return nil
	}

	return &tag
}
