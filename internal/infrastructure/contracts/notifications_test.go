package contracts_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts"
)

func TestProcessedLinkUpdateEventNormalize(t *testing.T) {
	t.Parallel()

	t.Run("trims description and defaults priority", func(t *testing.T) {
		t.Parallel()
		event := contracts.ProcessedLinkUpdateEvent{
			Description: "  release notes  ",
			TgChatIDs:   []int64{1},
		}
		event.Normalize()
		assert.Equal(t, "release notes", event.Description)
		assert.Equal(t, "MEDIUM", event.Priority)
	})

	t.Run("trims title, author, created_at, link_url, kind, source", func(t *testing.T) {
		t.Parallel()
		event := contracts.ProcessedLinkUpdateEvent{
			Description: "update",
			TgChatIDs:   []int64{1},
			Priority:    "NORMAL",
			Title:       "  Fix critical bug  ",
			Author:      "  octocat  ",
			CreatedAt:   "  2026-05-28T10:00:00Z  ",
			LinkURL:     "  https://github.com/user/repo  ",
			Kind:        "  issue  ",
			Source:      "  github_repo  ",
		}
		event.Normalize()
		assert.Equal(t, "Fix critical bug", event.Title)
		assert.Equal(t, "octocat", event.Author)
		assert.Equal(t, "2026-05-28T10:00:00Z", event.CreatedAt)
		assert.Equal(t, "https://github.com/user/repo", event.LinkURL)
		assert.Equal(t, "issue", event.Kind)
		assert.Equal(t, "github_repo", event.Source)
	})

	t.Run("preserves explicit priority", func(t *testing.T) {
		t.Parallel()
		event := contracts.ProcessedLinkUpdateEvent{
			Description: "update",
			TgChatIDs:   []int64{1},
			Priority:    "HIGH",
		}
		event.Normalize()
		assert.Equal(t, "HIGH", event.Priority)
	})

	t.Run("count zero defaults to 1", func(t *testing.T) {
		t.Parallel()
		event := contracts.ProcessedLinkUpdateEvent{
			Description: "update",
			TgChatIDs:   []int64{1},
			Priority:    "MEDIUM",
			Count:       0,
		}
		event.Normalize()
		assert.Equal(t, 1, event.Count)
	})

	t.Run("count already set is preserved", func(t *testing.T) {
		t.Parallel()
		event := contracts.ProcessedLinkUpdateEvent{
			Description: "update",
			TgChatIDs:   []int64{1},
			Priority:    "MEDIUM",
			Count:       3,
		}
		event.Normalize()
		assert.Equal(t, 3, event.Count)
	})
}

func TestProcessedLinkUpdateEventValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		event   contracts.ProcessedLinkUpdateEvent
		wantErr error
	}{
		{
			name: "valid event",
			event: contracts.ProcessedLinkUpdateEvent{
				LinkID:      1,
				Description: "some update",
				TgChatIDs:   []int64{1},
				Priority:    "MEDIUM",
			},
		},
		{
			name: "empty description",
			event: contracts.ProcessedLinkUpdateEvent{
				Description: "   ",
				TgChatIDs:   []int64{1},
				Priority:    "MEDIUM",
			},
			wantErr: contracts.ErrProcessedDescriptionRequired,
		},
		{
			name: "empty chat ids",
			event: contracts.ProcessedLinkUpdateEvent{
				Description: "update",
				Priority:    "MEDIUM",
			},
			wantErr: contracts.ErrProcessedChatIDsRequired,
		},
		{
			name: "invalid priority",
			event: contracts.ProcessedLinkUpdateEvent{
				Description: "update",
				TgChatIDs:   []int64{1},
				Priority:    "URGENT",
			},
			wantErr: contracts.ErrProcessedPriorityInvalid,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.event.Validate()
			if tt.wantErr == nil {
				require.NoError(t, err)
				return
			}

			require.Error(t, err)
			assert.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestLinkUpdateEventNormalize(t *testing.T) {
	t.Parallel()

	event := contracts.LinkUpdateEvent{
		LinkURL: "  https://github.com/user/repo  ",
		Message: "  updated  ",
	}

	event.Normalize()

	assert.Equal(t, "https://github.com/user/repo", event.LinkURL)
	assert.Equal(t, "updated", event.Message)
}

func TestLinkUpdateEventValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		event   contracts.LinkUpdateEvent
		wantErr error
	}{
		{
			name: "valid event",
			event: contracts.LinkUpdateEvent{
				LinkID:    1,
				LinkURL:   " https://github.com/user/repo ",
				Message:   " updated ",
				TgChatIDs: []int64{1, 2},
			},
		},
		{
			name: "empty link url",
			event: contracts.LinkUpdateEvent{
				Message:   "updated",
				TgChatIDs: []int64{1},
			},
			wantErr: contracts.ErrLinkUpdateURLRequired,
		},
		{
			name: "invalid link url",
			event: contracts.LinkUpdateEvent{
				LinkURL:   "not-a-url",
				Message:   "updated",
				TgChatIDs: []int64{1},
			},
			wantErr: contracts.ErrLinkUpdateURLInvalid,
		},
		{
			name: "empty message",
			event: contracts.LinkUpdateEvent{
				LinkURL:   "https://github.com/user/repo",
				Message:   "   ",
				TgChatIDs: []int64{1},
			},
			wantErr: contracts.ErrLinkUpdateMessageRequired,
		},
		{
			name: "empty chat ids",
			event: contracts.LinkUpdateEvent{
				LinkURL: "https://github.com/user/repo",
				Message: "updated",
			},
			wantErr: contracts.ErrLinkUpdateChatIDsRequired,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.event.Validate()
			if tt.wantErr == nil {
				require.NoError(t, err)
				return
			}

			require.Error(t, err)
			assert.ErrorIs(t, err, tt.wantErr)
		})
	}
}
