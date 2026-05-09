package httpin_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/command"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/query"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	httpin "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/in/http"
	memoryout "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/memory"
)

const testLinkURL = "https://github.com/user/repo"

type metadataFetcherStub struct{}

func (s metadataFetcherStub) FetchLastUpdatedAt(_ context.Context, _ domain.TrackedLink) (time.Time, error) {
	return time.Now().UTC(), nil
}

func TestScrapperHTTPContractScenarios(t *testing.T) {
	t.Parallel()

	type step struct {
		name          string
		method        string
		path          string
		headers       map[string]string
		body          string
		wantStatus    int
		wantNotStatus int
		assertBody    func(t *testing.T, body []byte)
	}

	type scenario struct {
		name  string
		steps []step
	}

	scenarios := []scenario{
		{
			name: "3.1 add and get link",
			steps: []step{
				{
					name:       "register chat",
					method:     http.MethodPost,
					path:       "/tg-chat/1",
					wantStatus: http.StatusOK,
				},
				{
					name:       "add link",
					method:     http.MethodPost,
					path:       "/links",
					headers:    map[string]string{"Tg-Chat-Id": "1"},
					body:       `{"link":"` + testLinkURL + `","tags":["work"]}`,
					wantStatus: http.StatusOK,
				},
				{
					name:       "get links",
					method:     http.MethodGet,
					path:       "/links",
					headers:    map[string]string{"Tg-Chat-Id": "1"},
					wantStatus: http.StatusOK,
					assertBody: func(t *testing.T, body []byte) {
						response := parseListLinksResponse(t, body)
						require.Equal(t, int32(1), response.Size)
						require.Len(t, response.Links, 1)
						assert.Equal(t, testLinkURL, response.Links[0].URL)
					},
				},
			},
		},
		{
			name: "3.2 add and remove link",
			steps: []step{
				{
					name:       "register chat",
					method:     http.MethodPost,
					path:       "/tg-chat/1",
					wantStatus: http.StatusOK,
				},
				{
					name:       "add link",
					method:     http.MethodPost,
					path:       "/links",
					headers:    map[string]string{"Tg-Chat-Id": "1"},
					body:       `{"link":"` + testLinkURL + `"}`,
					wantStatus: http.StatusOK,
				},
				{
					name:       "remove link",
					method:     http.MethodDelete,
					path:       "/links",
					headers:    map[string]string{"Tg-Chat-Id": "1"},
					body:       `{"link":"` + testLinkURL + `"}`,
					wantStatus: http.StatusOK,
				},
				{
					name:       "get links after remove",
					method:     http.MethodGet,
					path:       "/links",
					headers:    map[string]string{"Tg-Chat-Id": "1"},
					wantStatus: http.StatusOK,
					assertBody: func(t *testing.T, body []byte) {
						response := parseListLinksResponse(t, body)
						assert.Equal(t, int32(0), response.Size)
						assert.Empty(t, response.Links)
					},
				},
			},
		},
		{
			name: "3.3 remove from non-existent chat",
			steps: []step{
				{
					name:       "register chat",
					method:     http.MethodPost,
					path:       "/tg-chat/1",
					wantStatus: http.StatusOK,
				},
				{
					name:       "add link",
					method:     http.MethodPost,
					path:       "/links",
					headers:    map[string]string{"Tg-Chat-Id": "1"},
					body:       `{"link":"` + testLinkURL + `"}`,
					wantStatus: http.StatusOK,
				},
				{
					name:          "remove link from unknown chat",
					method:        http.MethodDelete,
					path:          "/links",
					headers:       map[string]string{"Tg-Chat-Id": "999"},
					body:          `{"link":"` + testLinkURL + `"}`,
					wantNotStatus: http.StatusOK,
				},
				{
					name:       "get links from original chat",
					method:     http.MethodGet,
					path:       "/links",
					headers:    map[string]string{"Tg-Chat-Id": "1"},
					wantStatus: http.StatusOK,
					assertBody: func(t *testing.T, body []byte) {
						response := parseListLinksResponse(t, body)
						require.Equal(t, int32(1), response.Size)
						require.Len(t, response.Links, 1)
						assert.Equal(t, testLinkURL, response.Links[0].URL)
					},
				},
			},
		},
		{
			name: "3.4 add link to non-existent chat",
			steps: []step{
				{
					name:       "register chat",
					method:     http.MethodPost,
					path:       "/tg-chat/1",
					wantStatus: http.StatusOK,
				},
				{
					name:          "add link to unknown chat",
					method:        http.MethodPost,
					path:          "/links",
					headers:       map[string]string{"Tg-Chat-Id": "2"},
					body:          `{"link":"` + testLinkURL + `"}`,
					wantNotStatus: http.StatusOK,
				},
			},
		},
		{
			name: "3.5 add link after chat deletion",
			steps: []step{
				{
					name:       "register chat",
					method:     http.MethodPost,
					path:       "/tg-chat/1",
					wantStatus: http.StatusOK,
				},
				{
					name:       "delete chat",
					method:     http.MethodDelete,
					path:       "/tg-chat/1",
					wantStatus: http.StatusOK,
				},
				{
					name:          "add link to deleted chat",
					method:        http.MethodPost,
					path:          "/links",
					headers:       map[string]string{"Tg-Chat-Id": "1"},
					body:          `{"link":"` + testLinkURL + `"}`,
					wantNotStatus: http.StatusOK,
				},
			},
		},
		{
			name: "3.6 delete non-existent chat",
			steps: []step{
				{
					name:       "delete unknown chat",
					method:     http.MethodDelete,
					path:       "/tg-chat/1",
					wantStatus: http.StatusNotFound,
				},
			},
		},
		{
			name: "3.7 manage link tags",
			steps: []step{
				{
					name:       "register chat",
					method:     http.MethodPost,
					path:       "/tg-chat/1",
					wantStatus: http.StatusOK,
				},
				{
					name:       "add link",
					method:     http.MethodPost,
					path:       "/links",
					headers:    map[string]string{"Tg-Chat-Id": "1"},
					body:       `{"link":"` + testLinkURL + `","tags":["work"]}`,
					wantStatus: http.StatusOK,
				},
				{
					name:       "add tag",
					method:     http.MethodPost,
					path:       "/links/tags",
					headers:    map[string]string{"Tg-Chat-Id": "1"},
					body:       `{"link":"` + testLinkURL + `","tag":"backend"}`,
					wantStatus: http.StatusOK,
				},
				{
					name:       "get tags",
					method:     http.MethodGet,
					path:       "/links/tags?link=" + url.QueryEscape(testLinkURL),
					headers:    map[string]string{"Tg-Chat-Id": "1"},
					wantStatus: http.StatusOK,
					assertBody: func(t *testing.T, body []byte) {
						response := parseListLinkTagsResponse(t, body)
						require.Equal(t, int32(2), response.Size)
						require.Equal(t, []string{"backend", "work"}, response.Tags)
					},
				},
				{
					name:       "remove tag",
					method:     http.MethodDelete,
					path:       "/links/tags",
					headers:    map[string]string{"Tg-Chat-Id": "1"},
					body:       `{"link":"` + testLinkURL + `","tag":"backend"}`,
					wantStatus: http.StatusOK,
				},
				{
					name:       "get tags after remove",
					method:     http.MethodGet,
					path:       "/links/tags?link=" + url.QueryEscape(testLinkURL),
					headers:    map[string]string{"Tg-Chat-Id": "1"},
					wantStatus: http.StatusOK,
					assertBody: func(t *testing.T, body []byte) {
						response := parseListLinkTagsResponse(t, body)
						require.Equal(t, int32(1), response.Size)
						require.Equal(t, []string{"work"}, response.Tags)
					},
				},
			},
		},
	}

	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			t.Parallel()

			server := newScrapperTestServer(t)
			defer server.Close()

			client := server.Client()

			for _, st := range sc.steps {
				status, body := request(
					t,
					client,
					st.method,
					server.URL+st.path,
					st.headers,
					st.body,
				)

				if st.wantStatus != 0 {
					require.Equal(t, st.wantStatus, status, "step: %s", st.name)
				}

				if st.wantNotStatus != 0 {
					require.NotEqual(t, st.wantNotStatus, status, "step: %s", st.name)
				}

				if st.assertBody != nil {
					st.assertBody(t, body)
				}
			}
		})
	}
}

func newScrapperTestServer(t *testing.T) *httptest.Server {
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
	)
	require.NoError(t, err)

	mux := http.NewServeMux()
	require.NoError(t, handler.Register(mux))

	return httptest.NewServer(mux)
}

func request(
	t *testing.T,
	client *http.Client,
	method string,
	requestURL string,
	headers map[string]string,
	body string,
) (int, []byte) {
	t.Helper()

	var payload io.Reader
	if body != "" {
		payload = strings.NewReader(body)
	}

	req, err := http.NewRequest(method, requestURL, payload)
	require.NoError(t, err)

	for key, value := range headers {
		req.Header.Set(key, value)
	}

	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}

	// #nosec G704 -- requestURL is produced by httptest.Server inside this test.
	resp, err := client.Do(req)
	require.NoError(t, err)

	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	return resp.StatusCode, respBody
}

type listLinksResponse struct {
	Links []linkResponse `json:"links"`
	Size  int32          `json:"size"`
}

type linkResponse struct {
	ID   int64    `json:"id"`
	URL  string   `json:"url"`
	Tags []string `json:"tags"`
}

type listLinkTagsResponse struct {
	Tags []string `json:"tags"`
	Size int32    `json:"size"`
}

func parseListLinksResponse(t *testing.T, body []byte) listLinksResponse {
	t.Helper()

	var response listLinksResponse
	require.NoError(t, json.Unmarshal(body, &response), "body=%s", string(body))

	return response
}

func parseListLinkTagsResponse(t *testing.T, body []byte) listLinkTagsResponse {
	t.Helper()

	var response listLinkTagsResponse
	require.NoError(t, json.Unmarshal(body, &response), "body=%s", string(body))

	return response
}
