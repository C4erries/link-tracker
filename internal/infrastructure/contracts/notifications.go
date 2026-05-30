package contracts

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

var (
	ErrLinkUpdateURLRequired        = errors.New("linkUrl is required")
	ErrLinkUpdateURLInvalid         = errors.New("linkUrl is invalid")
	ErrLinkUpdateMessageRequired    = errors.New("message is required")
	ErrLinkUpdateChatIDsRequired    = errors.New("tgChatIds is required")
	ErrProcessedDescriptionRequired = errors.New("processed event description is required")
	ErrProcessedChatIDsRequired     = errors.New("processed event tgChatIds is required")
	ErrProcessedPriorityInvalid     = errors.New("processed event priority must be LOW, MEDIUM or HIGH")
)

type LinkUpdateEvent struct {
	LinkID    int64   `json:"linkId"`
	LinkURL   string  `json:"linkUrl"`
	Message   string  `json:"message"`
	TgChatIDs []int64 `json:"tgChatIds"`
}

type RawLinkUpdateEvent struct {
	LinkID      int64   `json:"linkId"`
	LinkURL     string  `json:"linkUrl"`
	Description string  `json:"description"`
	Title       string  `json:"title"`
	Author      string  `json:"author"`
	CreatedAt   string  `json:"created_at"`
	Kind        string  `json:"kind"`
	Source      string  `json:"source"`
	TgChatIDs   []int64 `json:"tgChatIds"`
}

type ProcessedLinkUpdateEvent struct {
	LinkID      int64   `json:"linkId"`
	Description string  `json:"description"`
	Title       string  `json:"title"`
	TgChatIDs   []int64 `json:"tgChatIds"`
	Priority    string  `json:"priority"` // LOW | MEDIUM | HIGH
	Author      string  `json:"author"`
	CreatedAt   string  `json:"created_at"`
	LinkURL     string  `json:"link_url"`
	Kind        string  `json:"kind"`
	Source      string  `json:"source"`
	Count       int     `json:"count"`
}

var validProcessedPriorities = map[string]struct{}{
	"LOW":    {},
	"MEDIUM": {},
	"HIGH":   {},
}

func (e *ProcessedLinkUpdateEvent) Normalize() {
	if e == nil {
		return
	}

	e.Description = strings.TrimSpace(e.Description)
	e.Title = strings.TrimSpace(e.Title)
	e.Author = strings.TrimSpace(e.Author)
	e.CreatedAt = strings.TrimSpace(e.CreatedAt)
	e.LinkURL = strings.TrimSpace(e.LinkURL)
	e.Kind = strings.TrimSpace(e.Kind)
	e.Source = strings.TrimSpace(e.Source)
	if e.Priority == "" {
		e.Priority = "MEDIUM"
	}
	if e.Count < 1 {
		e.Count = 1
	}
}

func (e *ProcessedLinkUpdateEvent) Validate() error {
	if strings.TrimSpace(e.Description) == "" {
		return ErrProcessedDescriptionRequired
	}

	if len(e.TgChatIDs) == 0 {
		return ErrProcessedChatIDsRequired
	}

	if _, ok := validProcessedPriorities[e.Priority]; !ok {
		return fmt.Errorf("%w: %q", ErrProcessedPriorityInvalid, e.Priority)
	}

	return nil
}

func (e *LinkUpdateEvent) Normalize() {
	if e == nil {
		return
	}

	e.LinkURL = strings.TrimSpace(e.LinkURL)
	e.Message = strings.TrimSpace(e.Message)
}

func (e *LinkUpdateEvent) Validate() error {
	linkURL := strings.TrimSpace(e.LinkURL)
	if linkURL == "" {
		return ErrLinkUpdateURLRequired
	}

	if _, err := url.ParseRequestURI(linkURL); err != nil {
		return fmt.Errorf("%w: %w", ErrLinkUpdateURLInvalid, err)
	}

	if strings.TrimSpace(e.Message) == "" {
		return ErrLinkUpdateMessageRequired
	}

	if len(e.TgChatIDs) == 0 {
		return ErrLinkUpdateChatIDsRequired
	}

	return nil
}
