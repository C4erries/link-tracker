package query_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	scrapperquery "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/query"
	querymocks "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/query/mocks"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

func TestNewListLinkTagsHandlerRejectsNilQuerier(t *testing.T) {
	t.Parallel()

	handler, err := scrapperquery.NewListLinkTagsHandler(nil)
	require.Nil(t, handler)
	require.ErrorIs(t, err, scrapperquery.ErrLinkTagsQuerierNil)
}

func TestListLinkTagsHandlerNormalizesInputAndClonesTags(t *testing.T) {
	t.Parallel()

	sourceTags := []string{"work", "go"}

	querier := querymocks.NewLinkTagsQuerier(t)
	querier.EXPECT().
		ListLinkTags(mock.Anything, domain.ChatID(11), "https://github.com/golang/go", int32(0), int32(0)).
		Return(sourceTags, nil).
		Once()

	handler, err := scrapperquery.NewListLinkTagsHandler(querier)
	require.NoError(t, err)

	result, err := handler.Handle(context.Background(), scrapperquery.ListLinkTagsQuery{
		ChatID: 11,
		URL:    " https://github.com/golang/go ",
	})
	require.NoError(t, err)
	require.Equal(t, []string{"work", "go"}, result.Tags)

	sourceTags[0] = "mutated"

	require.Equal(t, []string{"work", "go"}, result.Tags)
}

func TestListLinkTagsHandlerForwardsPagination(t *testing.T) {
	t.Parallel()

	querier := querymocks.NewLinkTagsQuerier(t)
	querier.EXPECT().
		ListLinkTags(mock.Anything, domain.ChatID(7), "https://github.com/golang/go", int32(5), int32(20)).
		Return([]string{"go"}, nil).
		Once()

	handler, err := scrapperquery.NewListLinkTagsHandler(querier)
	require.NoError(t, err)

	result, err := handler.Handle(context.Background(), scrapperquery.ListLinkTagsQuery{
		ChatID: 7,
		URL:    "https://github.com/golang/go",
		Offset: 5,
		Limit:  20,
	})
	require.NoError(t, err)
	require.Equal(t, []string{"go"}, result.Tags)
}
