package httpin_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/command"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/query"
	httpin "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/in/http"
	httpmocks "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/in/http/mocks"
	memoryout "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/memory"
)

const cacheTestLinkURL = "https://github.com/user/cache-test"

func TestServerInvalidatesLinksCache(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		registerChat   bool
		wantStatus     int
		wantInvalidate bool
	}{
		{
			name:           "successful add link invalidates cache",
			registerChat:   true,
			wantStatus:     http.StatusOK,
			wantInvalidate: true,
		},
		{
			name:           "failed add link does not invalidate cache",
			registerChat:   false,
			wantStatus:     http.StatusNotFound,
			wantInvalidate: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cache := httpmocks.NewResponseCache(t)
			if tt.wantInvalidate {
				cache.EXPECT().
					Delete(mock.Anything, int64(1)).
					Return(nil)
			}

			server := newScrapperCacheTestServer(t, cache)
			defer server.Close()

			client := server.Client()
			if tt.registerChat {
				status, _ := request(t, client, http.MethodPost, server.URL+"/tg-chat/1", nil, "")
				require.Equal(t, http.StatusOK, status)
			}

			status, _ := request(
				t,
				client,
				http.MethodPost,
				server.URL+"/links",
				map[string]string{"Tg-Chat-Id": "1"},
				`{"link":"`+cacheTestLinkURL+`"}`,
			)

			assert.Equal(t, tt.wantStatus, status)
		})
	}
}

func newScrapperCacheTestServer(t *testing.T, cache httpin.ResponseCache) *httptest.Server {
	t.Helper()

	repository := memoryout.NewRepository()

	registerChatUseCase, err := command.NewRegisterChatHandler(repository)
	require.NoError(t, err)

	unregisterChatUseCase, err := command.NewUnregisterChatHandler(repository)
	require.NoError(t, err)

	addLinkUseCase, err := command.NewAddLinkHandler(repository, metadataFetcherStub{})
	require.NoError(t, err)

	removeLinkUseCase, err := command.NewRemoveLinkHandler(repository)
	require.NoError(t, err)

	listLinksQuery, err := query.NewListLinksHandler(repository)
	require.NoError(t, err)

	addLinkTagUseCase, err := command.NewAddLinkTagHandler(repository)
	require.NoError(t, err)

	removeLinkTagUseCase, err := command.NewRemoveLinkTagHandler(repository)
	require.NoError(t, err)

	listLinkTagsQuery, err := query.NewListLinkTagsHandler(repository)
	require.NoError(t, err)

	handler, err := httpin.NewHandler(
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		registerChatUseCase,
		unregisterChatUseCase,
		addLinkUseCase,
		removeLinkUseCase,
		listLinksQuery,
		addLinkTagUseCase,
		removeLinkTagUseCase,
		listLinkTagsQuery,
		cache,
	)
	require.NoError(t, err)

	mux := http.NewServeMux()
	require.NoError(t, handler.Register(mux))

	return httptest.NewServer(mux)
}
