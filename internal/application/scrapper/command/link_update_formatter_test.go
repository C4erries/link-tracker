//nolint:testpackage // formatter tests exercise package-private helpers directly.
package command

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

func TestFormatLinkUpdateMessage(t *testing.T) {
	t.Parallel()

	t.Run("formats issue notification", func(t *testing.T) {
		t.Parallel()

		link := &domain.TrackedLink{URL: "https://github.com/golang/go"}
		change := &domain.LinkChange{
			Kind:      domain.LinkChangeKindIssue,
			Title:     "net/http panic",
			Author:    "octocat",
			CreatedAt: time.Date(2026, time.March, 10, 12, 30, 0, 0, time.UTC),
			Preview:   "panic on malformed request",
			URL:       "https://github.com/golang/go/issues/1",
		}

		message := formatLinkUpdateMessage(link, change)

		assert.Equal(t, strings.Join([]string{
			"New issue",
			"Title: net/http panic",
			"Author: octocat",
			"Created: 2026-03-10T12:30:00Z",
			"Preview: panic on malformed request",
			"URL: https://github.com/golang/go/issues/1",
		}, "\n"), message)
	})

	t.Run("truncates preview and falls back to tracked link url", func(t *testing.T) {
		t.Parallel()

		link := &domain.TrackedLink{URL: "https://stackoverflow.com/questions/42/title"}
		change := &domain.LinkChange{
			Kind:      domain.LinkChangeKindAnswer,
			Title:     "How to Go?",
			Author:    "alice",
			CreatedAt: time.Date(2026, time.March, 10, 12, 30, 0, 0, time.UTC),
			Preview:   strings.Repeat("a", linkUpdatePreviewLimit+15),
		}

		message := formatLinkUpdateMessage(link, change)

		assert.Contains(t, message, "New answer")
		assert.Contains(t, message, "URL: https://stackoverflow.com/questions/42/title")
		assert.Contains(t, message, "Preview: "+strings.Repeat("a", linkUpdatePreviewLimit))
		assert.NotContains(t, message, strings.Repeat("a", linkUpdatePreviewLimit+1))
	})
}
