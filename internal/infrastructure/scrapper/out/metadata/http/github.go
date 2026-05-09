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
)

const gitHubAPIVersion = "2022-11-28"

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
