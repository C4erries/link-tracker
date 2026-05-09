package command_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	appscrapper "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper"
	scrappercommand "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/command"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	portsmocks "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports/mocks"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

func TestAddLinkHandlerMapsUnsupportedSource(t *testing.T) {
	t.Parallel()

	repository := portsmocks.NewRepository(t)
	metadataFetcher := portsmocks.NewLinkMetadataFetcher(t)

	metadataFetcher.EXPECT().
		FetchLastUpdatedAt(mock.Anything, domain.TrackedLink{
			URL:    "https://example.com/unsupported",
			Source: domain.LinkSourceUnknown,
		}).
		Return(time.Time{}, ports.ErrLinkUnsupportedSource).
		Once()

	handler, err := scrappercommand.NewAddLinkHandler(repository, metadataFetcher)
	require.NoError(t, err)

	_, err = handler.Handle(context.Background(), scrappercommand.AddLinkCommand{
		ChatID: 1,
		URL:    " https://example.com/unsupported ",
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, appscrapper.ErrLinkUnsupportedSource)
}
