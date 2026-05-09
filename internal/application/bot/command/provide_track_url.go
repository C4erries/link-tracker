package command

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	app "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

var (
	ErrTrackStateAwaitingURLRequired = errors.New("track state must be awaiting_url")
	ErrTrackURLInvalid               = errors.New("track url is invalid")
	ErrTrackURLUnsupportedSource     = errors.New("track url source is unsupported")
)

type ProvideTrackURLCommand struct {
	ChatID domain.ChatID
	URL    string
}

type ProvideTrackURLResult struct {
	URL      string
	Source   domain.LinkSource
	NewState domain.TrackState
}

type ProvideTrackURLHandler struct {
	repository ports.TrackRepository
	transactor app.Transactor
}

func NewProvideTrackURLHandler(repository ports.TrackRepository, transactor app.Transactor) (*ProvideTrackURLHandler, error) {
	if repository == nil {
		return nil, ports.ErrTrackRepositoryNil
	}

	if transactor == nil {
		return nil, app.ErrTransactorNil
	}

	return &ProvideTrackURLHandler{
		repository: repository,
		transactor: transactor,
	}, nil
}

func (h *ProvideTrackURLHandler) Handle(ctx context.Context, cmd ProvideTrackURLCommand) (ProvideTrackURLResult, error) {
	var result ProvideTrackURLResult

	err := h.transactor.WithTx(ctx, func(ctx context.Context) error {
		return h.repository.Update(ctx, cmd.ChatID, func(session *domain.TrackSession) error {
			if session.State != domain.TrackStateAwaitingURL {
				return ErrTrackStateAwaitingURLRequired
			}

			normalizedURL, source, err := validateTrackURLAndDetectSource(cmd.URL)
			if err != nil {
				return err
			}

			session.PendingURL = normalizedURL
			session.State = domain.TrackStateAwaitingTags

			result = ProvideTrackURLResult{
				URL:      normalizedURL,
				Source:   source,
				NewState: domain.TrackStateAwaitingTags,
			}

			return nil
		})
	})
	if err != nil {
		return ProvideTrackURLResult{}, fmt.Errorf("provide track url tx: %w", err)
	}

	return result, nil
}

func validateTrackURLAndDetectSource(rawURL string) (string, domain.LinkSource, error) {
	trackURL := strings.TrimSpace(rawURL)
	if trackURL == "" {
		return "", "", fmt.Errorf("%w: empty", ErrTrackURLInvalid)
	}

	parsed, err := url.ParseRequestURI(trackURL)
	if err != nil {
		return "", "", fmt.Errorf("%w: parse: %w", ErrTrackURLInvalid, err)
	}

	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", "", fmt.Errorf("%w: unsupported scheme %q", ErrTrackURLInvalid, parsed.Scheme)
	}

	host := strings.ToLower(parsed.Hostname())
	if host == "" {
		return "", "", fmt.Errorf("%w: empty host", ErrTrackURLInvalid)
	}

	host = strings.TrimPrefix(host, "www.")

	source, ok := detectLinkSource(host, parsed.Path)
	if !ok {
		return "", "", fmt.Errorf("%w: host=%q path=%q", ErrTrackURLUnsupportedSource, host, parsed.Path)
	}

	parsed.Fragment = ""

	return parsed.String(), source, nil
}

func detectLinkSource(host, path string) (domain.LinkSource, bool) {
	const (
		githubRepoSegments      = 2 // owner/repo
		stackoverflowMinSegment = 2 // questions/<id>
	)

	segments := pathSegments(path)

	switch host {
	case "github.com":
		if len(segments) == githubRepoSegments {
			return domain.LinkSourceGithubRepo, true
		}
	case "stackoverflow.com":
		if len(segments) >= stackoverflowMinSegment && (segments[0] == "questions" || segments[0] == "q") && isDigits(segments[1]) {
			return domain.LinkSourceStackOverflowQuestion, true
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

func isDigits(v string) bool {
	if v == "" {
		return false
	}

	for _, r := range v {
		if r < '0' || r > '9' {
			return false
		}
	}

	return true
}
