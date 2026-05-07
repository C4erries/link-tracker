package query_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/query"
	querymocks "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/query/mocks"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

func TestNewListTrackedLinksHandler(t *testing.T) {
	t.Parallel()

	_, err := query.NewListTrackedLinksHandler(nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, query.ErrTrackedLinksQueryGatewayNil)
}

func TestListTrackedLinksHandlerHandle(t *testing.T) {
	t.Parallel()

	t.Run("success", func(t *testing.T) {
		t.Parallel()

		querier := querymocks.NewTrackedLinksQueryGateway(t)
		h, err := query.NewListTrackedLinksHandler(querier)
		require.NoError(t, err)

		chatID := domain.ChatID(1)
		tag := "work"
		wantResult := query.ListTrackedLinksResult{
			Links: []query.TrackedLinkListItem{
				{
					ID:   1,
					URL:  "https://github.com/user/repo",
					Tags: []string{"work"},
				},
			},
			Size: 1,
		}

		querier.EXPECT().
			ListTrackedLinks(mock.Anything, chatID, &tag).
			Return(wantResult, nil).
			Once()

		got, err := h.Handle(context.Background(), chatID, &tag)
		require.NoError(t, err)
		assert.Equal(t, wantResult, got)
	})

	t.Run("gateway error", func(t *testing.T) {
		t.Parallel()

		querier := querymocks.NewTrackedLinksQueryGateway(t)
		h, err := query.NewListTrackedLinksHandler(querier)
		require.NoError(t, err)

		chatID := domain.ChatID(1)
		tag := "work"
		errGateway := errors.New("list tracked links failed")

		querier.EXPECT().
			ListTrackedLinks(mock.Anything, chatID, &tag).
			Return(query.ListTrackedLinksResult{}, errGateway).
			Once()

		_, err = h.Handle(context.Background(), chatID, &tag)
		require.Error(t, err)
		assert.ErrorIs(t, err, errGateway)
	})
}
