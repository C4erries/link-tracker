package bothttp

import (
	"context"
	"errors"
	"fmt"
	nethttp "net/http"
	"net/url"
	"strings"
	"time"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts"
)

var (
	ErrBaseURLInvalid   = errors.New("bot base url is invalid")
	ErrHTTPClientNil    = errors.New("http client is nil")
	ErrUnexpectedStatus = errors.New("unexpected status code")
)

type HTTPClient interface {
	Do(req *nethttp.Request) (*nethttp.Response, error)
}

const defaultHTTPTimeout = 5 * time.Second

type Sender struct {
	client ClientWithResponsesInterface
}

func NewSender(baseURL string, timeout time.Duration) (*Sender, error) {
	if timeout <= 0 {
		timeout = defaultHTTPTimeout
	}

	return NewSenderWithHTTPClient(baseURL, &nethttp.Client{Timeout: timeout})
}

func NewSenderWithHTTPClient(baseURL string, httpClient HTTPClient) (*Sender, error) {
	if httpClient == nil {
		return nil, ErrHTTPClientNil
	}

	normalizedBaseURL, err := normalizeBaseURL(baseURL)
	if err != nil {
		return nil, err
	}

	generatedClient, err := NewClientWithResponses(normalizedBaseURL, WithHTTPClient(httpClient))
	if err != nil {
		return nil, fmt.Errorf("create generated bot client: %w", err)
	}

	return &Sender{client: generatedClient}, nil
}

func (s *Sender) SendLinkUpdate(ctx context.Context, update ports.LinkUpdate) error {
	updateEvent := contracts.LinkUpdateToEvent(update)
	updateEvent.Normalize()

	if err := updateEvent.Validate(); err != nil {
		return fmt.Errorf("validate link update event: %w", err)
	}

	payload := PostUpdatesJSONRequestBody{
		LinkId:    updateEvent.LinkID,
		LinkUrl:   updateEvent.LinkURL,
		Message:   updateEvent.Message,
		TgChatIds: updateEvent.TgChatIDs,
	}

	response, err := s.client.PostUpdatesWithResponse(ctx, payload)
	if err != nil {
		return fmt.Errorf("post /updates: %w", err)
	}

	if response.StatusCode() != nethttp.StatusOK {
		return wrapUnexpectedStatus(
			"post /updates",
			response.StatusCode(),
			extractAPIDescription(response.JSON400),
			response.Body,
		)
	}

	return nil
}

func normalizeBaseURL(baseURL string) (string, error) {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		return "", fmt.Errorf("%w: empty", ErrBaseURLInvalid)
	}

	parsed, err := url.ParseRequestURI(baseURL)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrBaseURLInvalid, err)
	}

	if parsed.Scheme == "" || parsed.Host == "" {
		return "", fmt.Errorf("%w: scheme/host are required", ErrBaseURLInvalid)
	}

	return parsed.String(), nil
}

func extractAPIDescription(apiErr *ApiErrorResponse) string {
	if apiErr == nil || apiErr.Description == nil {
		return ""
	}

	return strings.TrimSpace(*apiErr.Description)
}

func wrapUnexpectedStatus(op string, statusCode int, description string, body []byte) error {
	if description != "" {
		return fmt.Errorf("%w: op=%s status=%d description=%s", ErrUnexpectedStatus, op, statusCode, description)
	}

	payload := strings.TrimSpace(string(body))
	if payload == "" {
		return fmt.Errorf("%w: op=%s status=%d", ErrUnexpectedStatus, op, statusCode)
	}

	return fmt.Errorf("%w: op=%s status=%d body=%s", ErrUnexpectedStatus, op, statusCode, payload)
}
