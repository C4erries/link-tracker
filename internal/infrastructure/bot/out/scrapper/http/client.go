package scrapperhttp

import (
	"context"
	"errors"
	"fmt"
	nethttp "net/http"
	"net/url"
	"strings"
	"time"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/query"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/transporterrors"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/slicesx"
)

var (
	ErrBaseURLInvalid   = errors.New("scrapper base url is invalid")
	ErrHTTPClientNil    = errors.New("http client is nil")
	ErrUnexpectedStatus = errors.New("unexpected status code")
)

type HTTPClient interface {
	Do(req *nethttp.Request) (*nethttp.Response, error)
}

const defaultHTTPTimeout = 5 * time.Second

type Gateway struct {
	client ClientWithResponsesInterface
}

func NewGateway(baseURL string, timeout time.Duration) (*Gateway, error) {
	if timeout <= 0 {
		timeout = defaultHTTPTimeout
	}

	return NewGatewayWithHTTPClient(baseURL, &nethttp.Client{Timeout: timeout})
}

func NewGatewayWithHTTPClient(baseURL string, httpClient HTTPClient) (*Gateway, error) {
	if httpClient == nil {
		return nil, ErrHTTPClientNil
	}

	normalizedBaseURL, err := normalizeBaseURL(baseURL)
	if err != nil {
		return nil, err
	}

	generatedClient, err := NewClientWithResponses(normalizedBaseURL, WithHTTPClient(httpClient))
	if err != nil {
		return nil, fmt.Errorf("create generated scrapper client: %w", err)
	}

	return &Gateway{client: generatedClient}, nil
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

func (g *Gateway) RegisterChat(ctx context.Context, chatID domain.ChatID) error {
	response, err := g.client.PostTgChatIdWithResponse(ctx, int64(chatID))
	if err != nil {
		return fmt.Errorf("post /tg-chat/{id}: %w", err)
	}

	if response.StatusCode() == nethttp.StatusConflict {
		return nil
	}

	if response.StatusCode() != nethttp.StatusOK {
		return wrapUnexpectedStatus(
			"post /tg-chat/{id}",
			response.StatusCode(),
			response.Body,
			response.JSON400,
			response.JSON409,
		)
	}

	return nil
}

func (g *Gateway) EnsureChatRegistered(ctx context.Context, chatID domain.ChatID) error {
	params := &GetLinksParams{TgChatId: int64(chatID)}

	response, err := g.client.GetLinksWithResponse(ctx, params)
	if err != nil {
		return fmt.Errorf("get /links: %w", err)
	}

	if response.StatusCode() == nethttp.StatusNotFound {
		return ports.ErrChatNotFound
	}

	if response.StatusCode() != nethttp.StatusOK {
		return wrapUnexpectedStatus(
			"get /links",
			response.StatusCode(),
			response.Body,
			response.JSON400,
			response.JSON404,
		)
	}

	return nil
}

func (g *Gateway) AddLink(
	ctx context.Context,
	chatID domain.ChatID,
	pendingURL string,
	tags []string,
) error {
	link := strings.TrimSpace(pendingURL)
	params := &PostLinksParams{TgChatId: int64(chatID)}
	body := PostLinksJSONRequestBody{
		Link: &link,
	}

	if len(tags) > 0 {
		normalizedTags := slicesx.CloneStrings(tags)
		body.Tags = &normalizedTags
	}

	response, err := g.client.PostLinksWithResponse(ctx, params, body)
	if err != nil {
		return fmt.Errorf("post /links: %w", err)
	}

	if response.StatusCode() == nethttp.StatusConflict {
		return ports.ErrLinkAlreadyTracked
	}

	if response.StatusCode() == nethttp.StatusNotFound {
		mappedErr := mapAddLinkNotFoundCode(extractAPIErrorCode(response.JSON404))
		if errors.Is(mappedErr, ports.ErrChatNotFound) {
			return ports.ErrChatNotFound
		}

		if errors.Is(mappedErr, ports.ErrLinkNotFound) {
			return ports.ErrLinkNotFound
		}
	}

	if response.StatusCode() != nethttp.StatusOK {
		return wrapUnexpectedStatus(
			"post /links",
			response.StatusCode(),
			response.Body,
			response.JSON400,
			response.JSON404,
			response.JSON409,
		)
	}

	return nil
}

func (g *Gateway) RemoveLink(ctx context.Context, chatID domain.ChatID, linkURL string) error {
	link := strings.TrimSpace(linkURL)
	params := &DeleteLinksParams{TgChatId: int64(chatID)}
	body := DeleteLinksJSONRequestBody{
		Link: &link,
	}

	response, err := g.client.DeleteLinksWithResponse(ctx, params, body)
	if err != nil {
		return fmt.Errorf("delete /links: %w", err)
	}

	if response.StatusCode() == nethttp.StatusOK {
		return nil
	}

	if response.StatusCode() == nethttp.StatusNotFound {
		mappedErr := mapDeleteLinkNotFoundCode(extractAPIErrorCode(response.JSON404))
		if errors.Is(mappedErr, ports.ErrChatNotFound) {
			return ports.ErrChatNotFound
		}

		if errors.Is(mappedErr, ports.ErrLinkNotTracked) {
			return ports.ErrLinkNotTracked
		}
	}

	return wrapUnexpectedStatus(
		"delete /links",
		response.StatusCode(),
		response.Body,
		response.JSON400,
		response.JSON404,
	)
}

func (g *Gateway) ListTrackedLinks(ctx context.Context, chatID domain.ChatID, tag *string) (query.ListTrackedLinksResult, error) {
	params := &GetLinksParams{TgChatId: int64(chatID)}

	response, err := g.client.GetLinksWithResponse(ctx, params)
	if err != nil {
		return query.ListTrackedLinksResult{}, fmt.Errorf("get /links: %w", err)
	}

	if response.StatusCode() != nethttp.StatusOK {
		if response.StatusCode() == nethttp.StatusNotFound {
			return query.ListTrackedLinksResult{}, ports.ErrChatNotFound
		}

		return query.ListTrackedLinksResult{}, wrapUnexpectedStatus(
			"get /links",
			response.StatusCode(),
			response.Body,
			response.JSON400,
			response.JSON404,
		)
	}

	if response.JSON200 == nil {
		return query.ListTrackedLinksResult{}, fmt.Errorf("%w: op=get /links status=%d", ErrUnexpectedStatus, response.StatusCode())
	}

	return mapListLinksResponseToQuery(response.JSON200, tag), nil
}

func wrapUnexpectedStatus(op string, statusCode int, body []byte, errorsList ...*ApiErrorResponse) error {
	errorCode := extractAPIErrorCode(errorsList...)
	description := ""

	for _, apiErr := range errorsList {
		if apiErr == nil || apiErr.Description == nil {
			continue
		}

		description = strings.TrimSpace(*apiErr.Description)
		if description != "" {
			break
		}
	}

	if errorCode != "" && description != "" {
		return fmt.Errorf(
			"%w: op=%s status=%d code=%s description=%s",
			ErrUnexpectedStatus,
			op,
			statusCode,
			errorCode,
			description,
		)
	}

	if errorCode != "" {
		return fmt.Errorf("%w: op=%s status=%d code=%s", ErrUnexpectedStatus, op, statusCode, errorCode)
	}

	if description != "" {
		return fmt.Errorf("%w: op=%s status=%d description=%s", ErrUnexpectedStatus, op, statusCode, description)
	}

	payload := strings.TrimSpace(string(body))
	if payload == "" {
		return fmt.Errorf("%w: op=%s status=%d", ErrUnexpectedStatus, op, statusCode)
	}

	return fmt.Errorf("%w: op=%s status=%d body=%s", ErrUnexpectedStatus, op, statusCode, payload)
}

func extractAPIErrorCode(errorsList ...*ApiErrorResponse) string {
	for _, apiErr := range errorsList {
		if apiErr == nil || apiErr.Code == nil {
			continue
		}

		code := strings.TrimSpace(*apiErr.Code)
		if code != "" {
			return code
		}
	}

	return ""
}

func mapAddLinkNotFoundCode(code string) error {
	normalized := strings.ToLower(strings.TrimSpace(code))
	switch normalized {
	case transporterrors.ScrapperCodeChatNotFound:
		return ports.ErrChatNotFound
	case transporterrors.ScrapperCodeLinkNotFound:
		return ports.ErrLinkNotFound
	default:
		return nil
	}
}

func mapDeleteLinkNotFoundCode(code string) error {
	normalized := strings.ToLower(strings.TrimSpace(code))
	switch normalized {
	case transporterrors.ScrapperCodeChatNotFound:
		return ports.ErrChatNotFound
	case transporterrors.ScrapperCodeLinkNotFound:
		return ports.ErrLinkNotTracked
	default:
		return nil
	}
}

func mapListLinksResponseToQuery(resp *ListLinksResponse, tag *string) query.ListTrackedLinksResult {
	normalizedTag := ""
	if tag != nil {
		normalizedTag = strings.ToLower(strings.TrimSpace(*tag))
	}

	var links []LinkResponse
	if resp != nil && resp.Links != nil {
		links = *resp.Links
	}

	items := make([]query.TrackedLinkListItem, 0, len(links))
	for _, link := range links {
		item := mapLinkResponseToQuery(link)
		if normalizedTag != "" && !hasTag(item.Tags, normalizedTag) {
			continue
		}

		items = append(items, item)
	}

	return query.ListTrackedLinksResult{
		Links: items,
		Size:  safeInt32Size(len(items)),
	}
}

func mapLinkResponseToQuery(link LinkResponse) query.TrackedLinkListItem {
	var id int64
	if link.Id != nil {
		id = *link.Id
	}

	urlValue := ""
	if link.Url != nil {
		urlValue = *link.Url
	}

	var tags []string
	if link.Tags != nil {
		tags = slicesx.CloneStrings(*link.Tags)
	}

	return query.TrackedLinkListItem{
		ID:   id,
		URL:  urlValue,
		Tags: tags,
	}
}

func hasTag(tags []string, tag string) bool {
	for _, rawTag := range tags {
		if strings.EqualFold(strings.TrimSpace(rawTag), tag) {
			return true
		}
	}

	return false
}

//nolint:gosec // bounded conversion to int32.
func safeInt32Size(size int) int32 {
	const maxInt32 = int(^uint32(0) >> 1)
	if size > maxInt32 {
		return int32(maxInt32)
	}

	return int32(size)
}
