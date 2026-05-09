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
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

type stackOverflowQuestionPayload struct {
	Items []struct {
		Title string `json:"title"`
	} `json:"items"`
}

type stackOverflowAnswerPayload struct {
	Items []struct {
		AnswerID     int64  `json:"answer_id"`
		CreationDate int64  `json:"creation_date"`
		Body         string `json:"body"`
		Owner        struct {
			DisplayName string `json:"display_name"`
		} `json:"owner"`
	} `json:"items"`
}

type stackOverflowCommentPayload struct {
	Items []struct {
		CommentID    int64  `json:"comment_id"`
		CreationDate int64  `json:"creation_date"`
		Body         string `json:"body"`
		Owner        struct {
			DisplayName string `json:"display_name"`
		} `json:"owner"`
	} `json:"items"`
}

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

func (f *Fetcher) observeStackOverflowQuestionChanges(
	ctx context.Context,
	link *domain.TrackedLink,
) (domain.LinkObservation, error) {
	questionID, err := parseStackOverflowQuestionID(link.URL)
	if err != nil {
		return domain.LinkObservation{}, err
	}

	title, err := f.fetchStackOverflowQuestionTitle(ctx, questionID)
	if err != nil {
		return domain.LinkObservation{}, err
	}

	answers, err := f.fetchStackOverflowAnswerChanges(ctx, questionID, link.LastObservedUpdatedAt)
	if err != nil {
		return domain.LinkObservation{}, err
	}

	comments, err := f.fetchStackOverflowCommentChanges(ctx, questionID, link.URL, title, link.LastObservedUpdatedAt)
	if err != nil {
		return domain.LinkObservation{}, err
	}

	changes := make([]domain.LinkChange, 0, len(answers)+len(comments))
	for _, answer := range answers {
		answer.Title = title
		changes = append(changes, answer)
	}

	changes = append(changes, comments...)

	return makeObservation(link.LastObservedUpdatedAt, changes), nil
}

func (f *Fetcher) fetchStackOverflowQuestionTitle(ctx context.Context, questionID int64) (string, error) {
	endpoint := buildStackOverflowEndpoint(
		f.stackOverflowBaseURL,
		"/questions/"+strconv.FormatInt(questionID, 10),
		url.Values{
			"site": []string{"stackoverflow"},
		},
	)

	request, err := nethttp.NewRequestWithContext(ctx, nethttp.MethodGet, endpoint, nethttp.NoBody)
	if err != nil {
		return "", fmt.Errorf("build stackoverflow question request: %w", err)
	}

	response, err := f.client.Do(request)
	if err != nil {
		return "", fmt.Errorf("stackoverflow question request failed: %w", err)
	}

	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != nethttp.StatusOK {
		if response.StatusCode == nethttp.StatusNotFound {
			return "", ports.ErrLinkResourceNotFound
		}

		return "", wrapUnexpectedStatus("stackoverflow question", response.StatusCode, response.Body)
	}

	var payload stackOverflowQuestionPayload
	if err = json.NewDecoder(response.Body).Decode(&payload); err != nil {
		return "", fmt.Errorf("%w: stackoverflow question decode: %w", ErrInvalidResponse, err)
	}

	if len(payload.Items) == 0 {
		return "", ports.ErrLinkResourceNotFound
	}

	title := normalizePlainText(payload.Items[0].Title)
	if title == "" {
		return "", fmt.Errorf("%w: stackoverflow title is empty", ErrInvalidResponse)
	}

	return title, nil
}

func (f *Fetcher) fetchStackOverflowAnswerChanges(
	ctx context.Context,
	questionID int64,
	lastObserved time.Time,
) ([]domain.LinkChange, error) {
	query := url.Values{
		"site":     []string{"stackoverflow"},
		"sort":     []string{"creation"},
		"order":    []string{"asc"},
		"pagesize": []string{"100"},
		"filter":   []string{"withbody"},
	}
	if !lastObserved.IsZero() {
		query.Set("fromdate", strconv.FormatInt(lastObserved.Unix()+1, 10))
	}

	endpoint := buildStackOverflowEndpoint(
		f.stackOverflowBaseURL,
		"/questions/"+strconv.FormatInt(questionID, 10)+"/answers",
		query,
	)

	request, err := nethttp.NewRequestWithContext(ctx, nethttp.MethodGet, endpoint, nethttp.NoBody)
	if err != nil {
		return nil, fmt.Errorf("build stackoverflow answers request: %w", err)
	}

	response, err := f.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("stackoverflow answers request failed: %w", err)
	}

	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != nethttp.StatusOK {
		if response.StatusCode == nethttp.StatusNotFound {
			return nil, ports.ErrLinkResourceNotFound
		}

		return nil, wrapUnexpectedStatus("stackoverflow answers", response.StatusCode, response.Body)
	}

	var payload stackOverflowAnswerPayload
	if err = json.NewDecoder(response.Body).Decode(&payload); err != nil {
		return nil, fmt.Errorf("%w: stackoverflow answers decode: %w", ErrInvalidResponse, err)
	}

	changes := make([]domain.LinkChange, 0, len(payload.Items))
	for _, item := range payload.Items {
		createdAt := time.Unix(item.CreationDate, 0).UTC()
		if item.CreationDate <= 0 || !createdAt.After(lastObserved) {
			continue
		}

		changes = append(changes, domain.LinkChange{
			Kind:      domain.LinkChangeKindAnswer,
			Author:    normalizePlainText(item.Owner.DisplayName),
			CreatedAt: createdAt,
			Preview:   normalizeHTMLPreview(item.Body),
			URL:       "https://stackoverflow.com/a/" + strconv.FormatInt(item.AnswerID, 10),
		})
	}

	return changes, nil
}

func (f *Fetcher) fetchStackOverflowCommentChanges(
	ctx context.Context,
	questionID int64,
	questionURL string,
	title string,
	lastObserved time.Time,
) ([]domain.LinkChange, error) {
	query := url.Values{
		"site":     []string{"stackoverflow"},
		"sort":     []string{"creation"},
		"order":    []string{"asc"},
		"pagesize": []string{"100"},
		"filter":   []string{"withbody"},
	}
	if !lastObserved.IsZero() {
		query.Set("fromdate", strconv.FormatInt(lastObserved.Unix()+1, 10))
	}

	endpoint := buildStackOverflowEndpoint(
		f.stackOverflowBaseURL,
		"/questions/"+strconv.FormatInt(questionID, 10)+"/comments",
		query,
	)

	request, err := nethttp.NewRequestWithContext(ctx, nethttp.MethodGet, endpoint, nethttp.NoBody)
	if err != nil {
		return nil, fmt.Errorf("build stackoverflow comments request: %w", err)
	}

	response, err := f.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("stackoverflow comments request failed: %w", err)
	}

	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != nethttp.StatusOK {
		if response.StatusCode == nethttp.StatusNotFound {
			return nil, ports.ErrLinkResourceNotFound
		}

		return nil, wrapUnexpectedStatus("stackoverflow comments", response.StatusCode, response.Body)
	}

	var payload stackOverflowCommentPayload
	if err = json.NewDecoder(response.Body).Decode(&payload); err != nil {
		return nil, fmt.Errorf("%w: stackoverflow comments decode: %w", ErrInvalidResponse, err)
	}

	changes := make([]domain.LinkChange, 0, len(payload.Items))
	for _, item := range payload.Items {
		createdAt := time.Unix(item.CreationDate, 0).UTC()
		if item.CreationDate <= 0 || !createdAt.After(lastObserved) {
			continue
		}

		changes = append(changes, domain.LinkChange{
			Kind:      domain.LinkChangeKindComment,
			Title:     title,
			Author:    normalizePlainText(item.Owner.DisplayName),
			CreatedAt: createdAt,
			Preview:   normalizeHTMLPreview(item.Body),
			URL:       strings.TrimSpace(questionURL) + "#comment" + strconv.FormatInt(item.CommentID, 10) + "_" + strconv.FormatInt(questionID, 10),
		})
	}

	return changes, nil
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

func buildStackOverflowEndpoint(baseURL, path string, query url.Values) string {
	endpoint := strings.TrimRight(baseURL, "/") + path
	if encoded := query.Encode(); encoded != "" {
		endpoint += "?" + encoded
	}

	return endpoint
}
