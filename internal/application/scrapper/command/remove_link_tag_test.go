package command_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	appscrapper "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper"
	scrappercommand "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/command"
	portsmocks "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports/mocks"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

func TestNewRemoveLinkTagHandlerRejectsNilRepository(t *testing.T) {
	t.Parallel()

	handler, err := scrappercommand.NewRemoveLinkTagHandler(nil)
	require.Nil(t, handler)
	require.ErrorIs(t, err, appscrapper.ErrRepositoryNil)
}

func TestRemoveLinkTagHandlerRejectsEmptyTag(t *testing.T) {
	t.Parallel()

	repository := portsmocks.NewLinkTagsRepository(t)
	handler, err := scrappercommand.NewRemoveLinkTagHandler(repository)
	require.NoError(t, err)

	err = handler.Handle(context.Background(), scrappercommand.RemoveLinkTagCommand{
		ChatID: 11,
		URL:    "https://github.com/golang/go",
		Tag:    "   ",
	})
	require.ErrorIs(t, err, appscrapper.ErrTagEmpty)
}

func TestRemoveLinkTagHandlerNormalizesInput(t *testing.T) {
	t.Parallel()

	repository := portsmocks.NewLinkTagsRepository(t)
	repository.EXPECT().
		RemoveLinkTag(mock.Anything, domain.ChatID(11), "https://github.com/golang/go", "go").
		Return(nil).
		Once()

	handler, err := scrappercommand.NewRemoveLinkTagHandler(repository)
	require.NoError(t, err)

	err = handler.Handle(context.Background(), scrappercommand.RemoveLinkTagCommand{
		ChatID: 11,
		URL:    " https://github.com/golang/go ",
		Tag:    " go ",
	})
	require.NoError(t, err)
}
