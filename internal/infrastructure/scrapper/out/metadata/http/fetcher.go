package metadatahttp

import (
	"context"
	"errors"
	"fmt"
	stdhtml "html"
	"io"
	nethttp "net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	xhtml "golang.org/x/net/html"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

const (
	defaultGitHubBaseURL        = "https://api.github.com"
	defaultStackOverflowBaseURL = "https://api.stackexchange.com/2.3"
)

var (
	ErrHTTPClientNil               = errors.New("http client is nil")
	ErrGitHubBaseURLInvalid        = errors.New("github base url is invalid")
	ErrStackOverflowBaseURLInvalid = errors.New("stackoverflow base url is invalid")
	ErrUnsupportedSource           = errors.New("unsupported link source")
	ErrUnexpectedStatus            = errors.New("unexpected status code")
	ErrInvalidResponse             = errors.New("invalid response payload")
)

type HTTPClient interface {
	Do(req *nethttp.Request) (*nethttp.Response, error)
}

type Config struct {
	GitHubBaseURL        string
	GitHubToken          string
	StackOverflowBaseURL string
}

const (
	defaultHTTPTimeout      = 5 * time.Second
	maxErrorBodyBytes       = 4 * 1024
	githubRepoSegments      = 2 // owner/repo
	stackoverflowMinSegment = 2 // questions/<id>

	githubHost        = "github.com"
	stackoverflowHost = "stackoverflow.com"
)

type Fetcher struct {
	client               HTTPClient
	gitHubBaseURL        string
	gitHubToken          string
	stackOverflowBaseURL string
}

func NewFetcher(cfg Config, timeout time.Duration) (*Fetcher, error) {
	if timeout <= 0 {
		timeout = defaultHTTPTimeout
	}

	return NewFetcherWithHTTPClient(cfg, &nethttp.Client{Timeout: timeout})
}

func NewFetcherWithHTTPClient(cfg Config, httpClient HTTPClient) (*Fetcher, error) {
	if httpClient == nil {
		return nil, ErrHTTPClientNil
	}

	gitHubBaseURL, err := normalizeBaseURL(cfg.GitHubBaseURL, defaultGitHubBaseURL, ErrGitHubBaseURLInvalid)
	if err != nil {
		return nil, err
	}

	stackOverflowBaseURL, err := normalizeBaseURL(cfg.StackOverflowBaseURL, defaultStackOverflowBaseURL, ErrStackOverflowBaseURLInvalid)
	if err != nil {
		return nil, err
	}

	return &Fetcher{
		client:               httpClient,
		gitHubBaseURL:        gitHubBaseURL,
		gitHubToken:          strings.TrimSpace(cfg.GitHubToken),
		stackOverflowBaseURL: stackOverflowBaseURL,
	}, nil
}

func (f *Fetcher) FetchLastUpdatedAt(ctx context.Context, link domain.TrackedLink) (time.Time, error) {
	source, err := resolveLinkSource(&link)
	if err != nil {
		return time.Time{}, err
	}

	switch source {
	case domain.LinkSourceGithubRepo:
		return mapFetchError(f.fetchGitHubRepoUpdatedAt(ctx, link.URL))
	case domain.LinkSourceStackOverflowQuestion:
		return mapFetchError(f.fetchStackOverflowQuestionUpdatedAt(ctx, link.URL))
	case domain.LinkSourceUnknown:
		return time.Time{}, fmt.Errorf("%w: source=%q", ports.ErrLinkUnsupportedSource, source)
	default:
		return time.Time{}, fmt.Errorf("%w: source=%q", ports.ErrLinkUnsupportedSource, source)
	}
}

func (f *Fetcher) ObserveChanges(ctx context.Context, link *domain.TrackedLink) (domain.LinkObservation, error) {
	if link == nil {
		return domain.LinkObservation{}, fmt.Errorf("%w: tracked link is nil", ErrInvalidResponse)
	}

	source, err := resolveLinkSource(link)
	if err != nil {
		return domain.LinkObservation{}, err
	}

	switch source {
	case domain.LinkSourceGithubRepo:
		return mapObservationError(f.observeGitHubRepoChanges(ctx, link))
	case domain.LinkSourceStackOverflowQuestion:
		return mapObservationError(f.observeStackOverflowQuestionChanges(ctx, link))
	case domain.LinkSourceUnknown:
		return domain.LinkObservation{}, fmt.Errorf("%w: source=%q", ports.ErrLinkUnsupportedSource, source)
	default:
		return domain.LinkObservation{}, fmt.Errorf("%w: source=%q", ports.ErrLinkUnsupportedSource, source)
	}
}

func mapFetchError(updatedAt time.Time, err error) (time.Time, error) {
	if err == nil {
		return updatedAt, nil
	}

	if errors.Is(err, ErrUnsupportedSource) {
		return time.Time{}, fmt.Errorf("%w: %w", ports.ErrLinkUnsupportedSource, err)
	}

	return time.Time{}, err
}

func mapObservationError(observation domain.LinkObservation, err error) (domain.LinkObservation, error) {
	if err == nil {
		return observation, nil
	}

	if errors.Is(err, ErrUnsupportedSource) {
		return domain.LinkObservation{}, fmt.Errorf("%w: %w", ports.ErrLinkUnsupportedSource, err)
	}

	return domain.LinkObservation{}, err
}

func resolveLinkSource(link *domain.TrackedLink) (domain.LinkSource, error) {
	if link == nil {
		return "", fmt.Errorf("%w: tracked link is nil", ErrInvalidResponse)
	}

	source := link.Source
	if source != domain.LinkSourceUnknown {
		return source, nil
	}

	detectedSource, ok := detectLinkSource(link.URL)
	if !ok {
		return "", fmt.Errorf("%w: url=%q", ports.ErrLinkUnsupportedSource, link.URL)
	}

	return detectedSource, nil
}

func normalizeBaseURL(rawURL, fallback string, baseErr error) (string, error) {
	value := strings.TrimSpace(rawURL)
	if value == "" {
		value = fallback
	}

	parsed, err := url.ParseRequestURI(value)
	if err != nil {
		return "", fmt.Errorf("%w: %w", baseErr, err)
	}

	if parsed.Scheme == "" || parsed.Host == "" {
		return "", fmt.Errorf("%w: scheme/host are required", baseErr)
	}

	return parsed.String(), nil
}

func wrapUnexpectedStatus(operation string, statusCode int, body io.Reader) error {
	raw, _ := io.ReadAll(io.LimitReader(body, maxErrorBodyBytes))

	payload := strings.TrimSpace(string(raw))
	if payload == "" {
		return fmt.Errorf("%w: op=%s status=%d", ErrUnexpectedStatus, operation, statusCode)
	}

	return fmt.Errorf("%w: op=%s status=%d body=%s", ErrUnexpectedStatus, operation, statusCode, payload)
}

func detectLinkSource(rawURL string) (domain.LinkSource, bool) {
	parsed, err := url.ParseRequestURI(strings.TrimSpace(rawURL))
	if err != nil {
		return "", false
	}

	host := strings.TrimPrefix(strings.ToLower(parsed.Hostname()), "www.")
	segments := pathSegments(parsed.Path)

	switch host {
	case githubHost:
		if len(segments) == githubRepoSegments {
			return domain.LinkSourceGithubRepo, true
		}
	case stackoverflowHost:
		if len(segments) >= stackoverflowMinSegment && (segments[0] == "questions" || segments[0] == "q") {
			if _, err = strconv.ParseInt(segments[1], 10, 64); err == nil {
				return domain.LinkSourceStackOverflowQuestion, true
			}
		}
	}

	return "", false
}

func pathSegments(path string) []string {
	raw := strings.Split(strings.Trim(path, "/"), "/")

	segments := make([]string, 0, len(raw))
	for _, part := range raw {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}

		segments = append(segments, part)
	}

	return segments
}

func makeObservation(lastObserved time.Time, changes []domain.LinkChange) domain.LinkObservation {
	observedAt := lastObserved.UTC()
	if len(changes) == 0 {
		return domain.LinkObservation{ObservedAt: observedAt}
	}

	sort.Slice(changes, func(i, j int) bool {
		if changes[i].CreatedAt.Equal(changes[j].CreatedAt) {
			return changes[i].URL < changes[j].URL
		}

		return changes[i].CreatedAt.Before(changes[j].CreatedAt)
	})

	observedAt = changes[len(changes)-1].CreatedAt.UTC()

	return domain.LinkObservation{
		ObservedAt: observedAt,
		Changes:    changes,
	}
}

func normalizePlainText(raw string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(raw)), " ")
}

func normalizeHTMLPreview(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}

	tokenizer := xhtml.NewTokenizer(strings.NewReader(trimmed))

	var builder strings.Builder

	for {
		switch tokenizer.Next() {
		case xhtml.ErrorToken:
			return normalizePlainText(stdhtml.UnescapeString(builder.String()))
		case xhtml.TextToken:
			text := strings.TrimSpace(string(tokenizer.Text()))
			if text == "" {
				continue
			}

			if builder.Len() > 0 {
				builder.WriteByte(' ')
			}

			builder.WriteString(text)
		case xhtml.StartTagToken,
			xhtml.EndTagToken,
			xhtml.SelfClosingTagToken,
			xhtml.CommentToken,
			xhtml.DoctypeToken:
			continue
		}
	}
}
