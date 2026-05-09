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

func TestNewAddLinkTagHandlerRejectsNilRepository(t *testing.T) {
	t.Parallel()

	handler, err := scrappercommand.NewAddLinkTagHandler(nil)
	require.Nil(t, handler)
	require.ErrorIs(t, err, appscrapper.ErrRepositoryNil)
}

func TestAddLinkTagHandlerRejectsEmptyTag(t *testing.T) {
	t.Parallel()

	repository := portsmocks.NewLinkTagsRepository(t)
	handler, err := scrappercommand.NewAddLinkTagHandler(repository)
	require.NoError(t, err)

	err = handler.Handle(context.Background(), scrappercommand.AddLinkTagCommand{
		ChatID: 11,
		URL:    "https://github.com/golang/go",
		Tag:    "   ",
	})
	require.ErrorIs(t, err, appscrapper.ErrTagEmpty)
}

func TestAddLinkTagHandlerNormalizesInput(t *testing.T) {
	t.Parallel()

	repository := portsmocks.NewLinkTagsRepository(t)
	repository.EXPECT().
		AddLinkTag(mock.Anything, domain.ChatID(11), "https://github.com/golang/go", "go").
		Return(nil).
		Once()

	handler, err := scrappercommand.NewAddLinkTagHandler(repository)
	require.NoError(t, err)

	err = handler.Handle(context.Background(), scrappercommand.AddLinkTagCommand{
		ChatID: 11,
		URL:    " https://github.com/golang/go ",
		Tag:    " go ",
	})
	require.NoError(t, err)
}
