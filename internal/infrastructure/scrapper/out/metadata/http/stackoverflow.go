package metadatahttp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	nethttp "net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
)

func (f *Fetcher) fetchStackOverflowQuestionUpdatedAt(ctx context.Context, rawURL string) (updatedAt time.Time, err error) {
	questionID, err := parseStackOverflowQuestionID(rawURL)
	if err != nil {
		return time.Time{}, err
	}

	base := strings.TrimRight(f.stackOverflowBaseURL, "/")
	endpoint := base + "/questions/" + strconv.FormatInt(questionID, 10) + "?site=stackoverflow"

	request, err := nethttp.NewRequestWithContext(ctx, nethttp.MethodGet, endpoint, nethttp.NoBody)
	if err != nil {
		return time.Time{}, fmt.Errorf("build stackoverflow request: %w", err)
	}

	response, err := f.client.Do(request)
	if err != nil {
		return time.Time{}, fmt.Errorf("stackoverflow request failed: %w", err)
	}

	defer func() {
		closeErr := response.Body.Close()
		if closeErr == nil {
			return
		}

		wrappedCloseErr := fmt.Errorf("close stackoverflow response body: %w", closeErr)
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

		return time.Time{}, wrapUnexpectedStatus("stackoverflow questions", response.StatusCode, response.Body)
	}

	var payload struct {
		Items []struct {
			LastActivityDate int64 `json:"last_activity_date"`
		} `json:"items"`
	}
	if err = json.NewDecoder(response.Body).Decode(&payload); err != nil {
		return time.Time{}, fmt.Errorf("%w: stackoverflow decode: %w", ErrInvalidResponse, err)
	}

	if len(payload.Items) == 0 {
		return time.Time{}, ports.ErrLinkResourceNotFound
	}

	unixTS := payload.Items[0].LastActivityDate
	if unixTS <= 0 {
		return time.Time{}, fmt.Errorf("%w: stackoverflow last_activity_date is invalid", ErrInvalidResponse)
	}

	updatedAt = time.Unix(unixTS, 0).UTC()

	return updatedAt, nil
}

func parseStackOverflowQuestionID(rawURL string) (int64, error) {
	parsed, err := url.ParseRequestURI(strings.TrimSpace(rawURL))
	if err != nil {
		return 0, fmt.Errorf("%w: stackoverflow parse url: %w", ErrInvalidResponse, err)
	}

	host := strings.TrimPrefix(strings.ToLower(parsed.Hostname()), "www.")
	if host != "stackoverflow.com" {
		return 0, fmt.Errorf("%w: stackoverflow host=%q", ErrUnsupportedSource, host)
	}

	segments := pathSegments(parsed.Path)
	if len(segments) < stackoverflowMinSegment {
		return 0, fmt.Errorf("%w: stackoverflow path=%q", ErrInvalidResponse, parsed.Path)
	}

	if segments[0] != "questions" && segments[0] != "q" {
		return 0, fmt.Errorf("%w: stackoverflow path=%q", ErrInvalidResponse, parsed.Path)
	}

	questionID, err := strconv.ParseInt(segments[1], 10, 64)
	if err != nil || questionID <= 0 {
		return 0, fmt.Errorf("%w: stackoverflow id=%q", ErrInvalidResponse, segments[1])
	}

	return questionID, nil
}
