package metadatahttp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	nethttp "net/http"
	"net/url"
	"strings"
	"time"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

const gitHubAPIVersion = "2022-11-28"

type gitHubIssueItem struct {
	HTMLURL   string    `json:"html_url"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
	User      struct {
		Login string `json:"login"`
	} `json:"user"`
	PullRequest *struct {
		URL string `json:"url"`
	} `json:"pull_request"`
}

func (f *Fetcher) fetchGitHubRepoUpdatedAt(ctx context.Context, rawURL string) (updatedAt time.Time, err error) {
	owner, repo, err := parseGitHubRepo(rawURL)
	if err != nil {
		return time.Time{}, err
	}

	endpoint := strings.TrimRight(f.gitHubBaseURL, "/") + "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo)

	request, err := nethttp.NewRequestWithContext(ctx, nethttp.MethodGet, endpoint, nethttp.NoBody)
	if err != nil {
		return time.Time{}, fmt.Errorf("build github request: %w", err)
	}

	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("X-GitHub-Api-Version", gitHubAPIVersion)

	if f.gitHubToken != "" {
		request.Header.Set("Authorization", "Bearer "+f.gitHubToken)
	}

	response, err := f.client.Do(request)
	if err != nil {
		return time.Time{}, fmt.Errorf("github request failed: %w", err)
	}

	defer func() {
		closeErr := response.Body.Close()
		if closeErr == nil {
			return
		}

		wrappedCloseErr := fmt.Errorf("close github response body: %w", closeErr)
		if err == nil {
			err = wrappedCloseErr
			return
		}

		err = errors.Join(err, wrappedCloseErr)
	}()

	if response.StatusCode != nethttp.StatusOK {
		if response.StatusCode == nethttp.StatusNotFound {
			return time.Time{}, ports.ErrLinkResourceNotFound
		}

		return time.Time{}, wrapUnexpectedStatus("github repos", response.StatusCode, response.Body)
	}

	var payload struct {
		UpdatedAt time.Time `json:"updated_at"`
	}
	if err = json.NewDecoder(response.Body).Decode(&payload); err != nil {
		return time.Time{}, fmt.Errorf("%w: github decode: %w", ErrInvalidResponse, err)
	}

	if payload.UpdatedAt.IsZero() {
		return time.Time{}, fmt.Errorf("%w: github updated_at is empty", ErrInvalidResponse)
	}

	updatedAt = payload.UpdatedAt.UTC()

	return updatedAt, nil
}

func (f *Fetcher) observeGitHubRepoChanges(
	ctx context.Context,
	link *domain.TrackedLink,
) (domain.LinkObservation, error) {
	owner, repo, err := parseGitHubRepo(link.URL)
	if err != nil {
		return domain.LinkObservation{}, err
	}

	request, err := f.newGitHubIssuesRequest(ctx, owner, repo)
	if err != nil {
		return domain.LinkObservation{}, err
	}

	payload, err := f.fetchGitHubIssues(request)
	if err != nil {
		return domain.LinkObservation{}, err
	}

	changes := mapGitHubIssuesToChanges(payload, link.LastObservedUpdatedAt)

	return makeObservation(link.LastObservedUpdatedAt, changes), nil
}

func (f *Fetcher) newGitHubIssuesRequest(
	ctx context.Context,
	owner string,
	repo string,
) (*nethttp.Request, error) {
	query := url.Values{}
	query.Set("state", "all")
	query.Set("sort", "created")
	query.Set("direction", "desc")
	query.Set("per_page", "100")

	endpoint := strings.TrimRight(f.gitHubBaseURL, "/") +
		"/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) +
		"/issues?" + query.Encode()

	request, err := nethttp.NewRequestWithContext(ctx, nethttp.MethodGet, endpoint, nethttp.NoBody)
	if err != nil {
		return nil, fmt.Errorf("build github issues request: %w", err)
	}

	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("X-GitHub-Api-Version", gitHubAPIVersion)

	if f.gitHubToken != "" {
		request.Header.Set("Authorization", "Bearer "+f.gitHubToken)
	}

	return request, nil
}

func (f *Fetcher) fetchGitHubIssues(request *nethttp.Request) (payload []gitHubIssueItem, err error) {
	response, err := f.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("github issues request failed: %w", err)
	}

	defer func() {
		closeErr := response.Body.Close()
		if closeErr == nil {
			return
		}

		wrappedCloseErr := fmt.Errorf("close github issues response body: %w", closeErr)
		if err == nil {
			err = wrappedCloseErr
			return
		}

		err = errors.Join(err, wrappedCloseErr)
	}()

	if response.StatusCode != nethttp.StatusOK {
		if response.StatusCode == nethttp.StatusNotFound {
			return nil, ports.ErrLinkResourceNotFound
		}

		return nil, wrapUnexpectedStatus("github issues", response.StatusCode, response.Body)
	}

	if err = json.NewDecoder(response.Body).Decode(&payload); err != nil {
		return nil, fmt.Errorf("%w: github issues decode: %w", ErrInvalidResponse, err)
	}

	return payload, nil
}

func mapGitHubIssuesToChanges(payload []gitHubIssueItem, lastObserved time.Time) []domain.LinkChange {
	changes := make([]domain.LinkChange, 0, len(payload))
	for _, item := range payload {
		createdAt := item.CreatedAt.UTC()
		if createdAt.IsZero() || !createdAt.After(lastObserved) {
			continue
		}

		changeKind := domain.LinkChangeKindIssue
		if item.PullRequest != nil {
			changeKind = domain.LinkChangeKindPullRequest
		}

		changes = append(changes, domain.LinkChange{
			Kind:      changeKind,
			Title:     normalizePlainText(item.Title),
			Author:    normalizePlainText(item.User.Login),
			CreatedAt: createdAt,
			Preview:   normalizePlainText(item.Body),
			URL:       strings.TrimSpace(item.HTMLURL),
		})
	}

	return changes
}

func parseGitHubRepo(rawURL string) (string, string, error) {
	parsed, err := url.ParseRequestURI(strings.TrimSpace(rawURL))
	if err != nil {
		return "", "", fmt.Errorf("%w: github parse url: %w", ErrInvalidResponse, err)
	}

	host := strings.TrimPrefix(strings.ToLower(parsed.Hostname()), "www.")
	if host != "github.com" {
		return "", "", fmt.Errorf("%w: github host=%q", ErrUnsupportedSource, host)
	}

	segments := pathSegments(parsed.Path)
	if len(segments) != githubRepoSegments {
		return "", "", fmt.Errorf("%w: github path=%q", ErrInvalidResponse, parsed.Path)
	}

	return segments[0], segments[1], nil
}
