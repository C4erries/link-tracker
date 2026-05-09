package command

import (
	"strings"
	"time"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

const linkUpdatePreviewLimit = 200

func formatLinkUpdateMessage(link *domain.TrackedLink, change *domain.LinkChange) string {
	if change == nil {
		return ""
	}

	lines := []string{
		formatLinkChangeHeading(change.Kind),
		"Title: " + formatLinkUpdateField(change.Title),
		"Author: " + formatLinkUpdateField(change.Author),
		"Created: " + formatLinkUpdateTime(change.CreatedAt),
		"Preview: " + formatLinkUpdateField(truncateLinkUpdatePreview(change.Preview)),
		"URL: " + formatLinkUpdateField(linkChangeURL(link, change)),
	}

	return strings.Join(lines, "\n")
}

func formatLinkChangeHeading(kind domain.LinkChangeKind) string {
	switch kind {
	case domain.LinkChangeKindIssue:
		return "New issue"
	case domain.LinkChangeKindPullRequest:
		return "New pull request"
	case domain.LinkChangeKindAnswer:
		return "New answer"
	case domain.LinkChangeKindComment:
		return "New comment"
	default:
		return "Link update"
	}
}

func formatLinkUpdateTime(value time.Time) string {
	if value.IsZero() {
		return "-"
	}

	return value.UTC().Format(time.RFC3339)
}

func formatLinkUpdateField(value string) string {
	normalized := strings.Join(strings.Fields(strings.TrimSpace(value)), " ")
	if normalized == "" {
		return "-"
	}

	return normalized
}

func truncateLinkUpdatePreview(preview string) string {
	normalized := strings.Join(strings.Fields(strings.TrimSpace(preview)), " ")
	if normalized == "" {
		return ""
	}

	runes := []rune(normalized)
	if len(runes) <= linkUpdatePreviewLimit {
		return normalized
	}

	return string(runes[:linkUpdatePreviewLimit])
}

func linkChangeURL(link *domain.TrackedLink, change *domain.LinkChange) string {
	if change != nil {
		if url := strings.TrimSpace(change.URL); url != "" {
			return url
		}
	}

	if link == nil {
		return ""
	}

	return strings.TrimSpace(link.URL)
}
