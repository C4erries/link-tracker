package contracts

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

var (
	ErrLinkUpdateURLRequired     = errors.New("linkUrl is required")
	ErrLinkUpdateURLInvalid      = errors.New("linkUrl is invalid")
	ErrLinkUpdateMessageRequired = errors.New("message is required")
	ErrLinkUpdateChatIDsRequired = errors.New("tgChatIds is required")
)

type LinkUpdateEvent struct {
	LinkID    int64   `json:"linkId"`
	LinkURL   string  `json:"linkUrl"`
	Message   string  `json:"message"`
	TgChatIDs []int64 `json:"tgChatIds"`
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
