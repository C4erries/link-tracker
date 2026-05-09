//go:build integration
// +build integration

package testcontainers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	"github.com/valkey-io/valkey-go"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/command"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/query"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	httpin "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/in/http"
	responsecache "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/cache/response"
	memoryout "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/memory"
)

const (
	valkeyImageName          = "valkey/valkey:9.0-alpine"
	valkeyTestFirstLinkURL   = "https://github.com/golang/go"
	valkeyTestSecondLinkURL  = "https://github.com/golang/tools"
	valkeyTestCacheTTL       = time.Second
	valkeyContainerPort      = "6379/tcp"
	valkeyContainerTimeout   = 60 * time.Second
	valkeyEventuallyTimeout  = 5 * time.Second
	valkeyEventuallyInterval = 100 * time.Millisecond
)

func TestValkeyResponseCacheIntegration(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		run  func(t *testing.T, fixture *valkeyCacheFixture)
	}{
		{
			name: "stores response body and index entry",
			run: func(t *testing.T, fixture *valkeyCacheFixture) {
				t.Helper()

				ctx := context.Background()
				key := cacheKeyForTest(101, "/links")
				body := []byte(`{"links":[{"id":1,"url":"https://github.com/golang/go","tags":["work"]}],"size":1}`)

				err := fixture.cache.Set(ctx, 101, key, body)
				require.NoError(t, err)

				rawBody, ok := getRawCachedBody(t, ctx, fixture.client, key)
				require.True(t, ok)
				assert.Equal(t, body, rawBody)

				indexMembers := getIndexMembers(t, ctx, fixture.client, 101)
				assert.Equal(t, []string{key}, indexMembers)

				cachedBody, ok, err := fixture.cache.Get(ctx, key)
				require.NoError(t, err)
				require.True(t, ok)
				assert.Equal(t, body, cachedBody)
			},
		},
		{
			name: "removes cached response and index on delete",
			run: func(t *testing.T, fixture *valkeyCacheFixture) {
				t.Helper()

				ctx := context.Background()
				key := cacheKeyForTest(102, "/links")
				body := []byte(`{"links":[],"size":0}`)

				err := fixture.cache.Set(ctx, 102, key, body)
				require.NoError(t, err)

				err = fixture.cache.Delete(ctx, 102)
				require.NoError(t, err)

				_, ok, err := fixture.cache.Get(ctx, key)
				require.NoError(t, err)
				assert.False(t, ok)

				indexMembers := getIndexMembers(t, ctx, fixture.client, 102)
				assert.Empty(t, indexMembers)
			},
		},
		{
			name: "expires cached response by ttl",
			run: func(t *testing.T, fixture *valkeyCacheFixture) {
				t.Helper()

				ctx := context.Background()
				key := cacheKeyForTest(103, "/links")
				body := []byte(`{"links":[],"size":0}`)

				err := fixture.cache.Set(ctx, 103, key, body)
				require.NoError(t, err)

				require.Eventually(t, func() bool {
					_, ok, getErr := fixture.cache.Get(ctx, key)
					return getErr == nil && !ok
				}, valkeyEventuallyTimeout, valkeyEventuallyInterval)
			},
		},
	}

	for _, tt := range tests {
		tt := tt

		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := context.Background()
			fixture := newValkeyCacheFixture(t, ctx, valkeyTestCacheTTL)
			t.Cleanup(func() {
				fixture.close(t, ctx)
			})

			tt.run(t, fixture)
		})
	}
}

func TestScrapperHTTPCacheIntegration(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		run  func(t *testing.T, fixture *scrapperValkeyFixture)
	}{
		{
			name: "post links invalidates cached list response",
			run: func(t *testing.T, fixture *scrapperValkeyFixture) {
				t.Helper()

				registerChat(t, fixture.server.URL, fixture.server.Client(), 201)
				addLink(t, fixture.server.URL, fixture.server.Client(), 201, valkeyTestFirstLinkURL)

				status, body := requestJSON(
					t,
					fixture.server.Client(),
					http.MethodGet,
					fixture.server.URL+"/links",
					map[string]string{"Tg-Chat-Id": "201"},
					"",
				)
				require.Equal(t, http.StatusOK, status)
				require.Equal(t, int32(1), parseListLinksResponseForTest(t, body).Size)

				key := cacheKeyForTest(201, "/links")
				_, ok := getRawCachedBody(t, context.Background(), fixture.cacheFixture.client, key)
				require.True(t, ok)

				addLink(t, fixture.server.URL, fixture.server.Client(), 201, valkeyTestSecondLinkURL)

				_, ok = getRawCachedBody(t, context.Background(), fixture.cacheFixture.client, key)
				assert.False(t, ok)
				assert.Empty(t, getIndexMembers(t, context.Background(), fixture.cacheFixture.client, 201))

				status, body = requestJSON(
					t,
					fixture.server.Client(),
					http.MethodGet,
					fixture.server.URL+"/links",
					map[string]string{"Tg-Chat-Id": "201"},
					"",
				)
				require.Equal(t, http.StatusOK, status)
				require.Equal(t, int32(2), parseListLinksResponseForTest(t, body).Size)
			},
		},
		{
			name: "ttl expiration forces fresh response build",
			run: func(t *testing.T, fixture *scrapperValkeyFixture) {
				t.Helper()

				ctx := context.Background()
				registerChat(t, fixture.server.URL, fixture.server.Client(), 202)
				addLink(t, fixture.server.URL, fixture.server.Client(), 202, valkeyTestFirstLinkURL)

				status, body := requestJSON(
					t,
					fixture.server.Client(),
					http.MethodGet,
					fixture.server.URL+"/links",
					map[string]string{"Tg-Chat-Id": "202"},
					"",
				)
				require.Equal(t, http.StatusOK, status)
				require.Equal(t, int32(1), parseListLinksResponseForTest(t, body).Size)

				_, err := fixture.repository.AddLink(ctx, 202, valkeyTestSecondLinkURL, []string{"backend"})
				require.NoError(t, err)

				status, body = requestJSON(
					t,
					fixture.server.Client(),
					http.MethodGet,
					fixture.server.URL+"/links",
					map[string]string{"Tg-Chat-Id": "202"},
					"",
				)
				require.Equal(t, http.StatusOK, status)
				require.Equal(t, int32(1), parseListLinksResponseForTest(t, body).Size)

				key := cacheKeyForTest(202, "/links")
				require.Eventually(t, func() bool {
					_, ok, getErr := fixture.cacheFixture.cache.Get(ctx, key)
					return getErr == nil && !ok
				}, valkeyEventuallyTimeout, valkeyEventuallyInterval)

				status, body = requestJSON(
					t,
					fixture.server.Client(),
					http.MethodGet,
					fixture.server.URL+"/links",
					map[string]string{"Tg-Chat-Id": "202"},
					"",
				)
				require.Equal(t, http.StatusOK, status)
				require.Equal(t, int32(2), parseListLinksResponseForTest(t, body).Size)
			},
		},
	}

	for _, tt := range tests {
		tt := tt

		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := context.Background()
			fixture := newScrapperValkeyFixture(t, ctx, valkeyTestCacheTTL)
			t.Cleanup(func() {
				fixture.close(t, ctx)
			})

			tt.run(t, fixture)
		})
	}
}

type valkeyCacheFixture struct {
	container testcontainers.Container
	client    valkey.Client
	cache     *responsecache.Cache
}

func newValkeyCacheFixture(t *testing.T, ctx context.Context, ttl time.Duration) *valkeyCacheFixture {
	t.Helper()

	container, client := startValkeyContainer(t, ctx)
	cache, err := responsecache.New(client, ttl, 0)
	require.NoError(t, err)

	return &valkeyCacheFixture{
		container: container,
		client:    client,
		cache:     cache,
	}
}

func (f *valkeyCacheFixture) close(t *testing.T, ctx context.Context) {
	t.Helper()

	if f.cache != nil {
		f.cache.Close()
	}

	if f.container != nil {
		require.NoError(t, f.container.Terminate(ctx))
	}
}

type scrapperValkeyFixture struct {
	cacheFixture *valkeyCacheFixture
	repository   *memoryout.Repository
	server       *httptest.Server
}

func newScrapperValkeyFixture(t *testing.T, ctx context.Context, ttl time.Duration) *scrapperValkeyFixture {
	t.Helper()

	cacheFixture := newValkeyCacheFixture(t, ctx, ttl)
	repository := memoryout.NewRepository()

	registerChatUseCase, err := command.NewRegisterChatHandler(repository)
	require.NoError(t, err)

	unregisterChatUseCase, err := command.NewUnregisterChatHandler(repository)
	require.NoError(t, err)

	addLinkUseCase, err := command.NewAddLinkHandler(repository, valkeyMetadataFetcherStub{})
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
		cacheFixture.cache,
	)
	require.NoError(t, err)

	mux := http.NewServeMux()
	require.NoError(t, handler.Register(mux))

	return &scrapperValkeyFixture{
		cacheFixture: cacheFixture,
		repository:   repository,
		server:       httptest.NewServer(mux),
	}
}

func (f *scrapperValkeyFixture) close(t *testing.T, ctx context.Context) {
	t.Helper()

	if f.server != nil {
		f.server.Close()
	}

	if f.cacheFixture != nil {
		f.cacheFixture.close(t, ctx)
	}
}

type valkeyMetadataFetcherStub struct{}

func (valkeyMetadataFetcherStub) FetchLastUpdatedAt(_ context.Context, _ domain.TrackedLink) (time.Time, error) {
	return time.Now().UTC(), nil
}

func startValkeyContainer(t *testing.T, ctx context.Context) (testcontainers.Container, valkey.Client) {
	t.Helper()

	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        valkeyImageName,
			ExposedPorts: []string{valkeyContainerPort},
			WaitingFor: wait.ForListeningPort(valkeyContainerPort).
				WithStartupTimeout(valkeyContainerTimeout),
		},
		Started: true,
	})
	require.NoError(t, err)

	host, err := container.Host(ctx)
	require.NoError(t, err)

	port, err := container.MappedPort(ctx, valkeyContainerPort)
	require.NoError(t, err)

	client, err := valkey.NewClient(valkey.ClientOption{
		InitAddress: []string{fmt.Sprintf("%s:%s", host, port.Port())},
	})
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		return client.Do(ctx, client.B().Ping().Build()).Error() == nil
	}, valkeyEventuallyTimeout, valkeyEventuallyInterval)

	return container, client
}

func registerChat(t *testing.T, baseURL string, client *http.Client, chatID int64) {
	t.Helper()

	status, _ := requestJSON(
		t,
		client,
		http.MethodPost,
		fmt.Sprintf("%s/tg-chat/%d", baseURL, chatID),
		nil,
		"",
	)
	require.Equal(t, http.StatusOK, status)
}

func addLink(t *testing.T, baseURL string, client *http.Client, chatID int64, linkURL string) {
	t.Helper()

	status, _ := requestJSON(
		t,
		client,
		http.MethodPost,
		baseURL+"/links",
		map[string]string{"Tg-Chat-Id": fmt.Sprintf("%d", chatID)},
		fmt.Sprintf(`{"link":"%s"}`, linkURL),
	)
	require.Equal(t, http.StatusOK, status)
}

func requestJSON(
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

	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	responseBody, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	return resp.StatusCode, responseBody
}

type listLinksResponseForTest struct {
	Links []struct {
		ID   int64    `json:"id"`
		URL  string   `json:"url"`
		Tags []string `json:"tags"`
	} `json:"links"`
	Size int32 `json:"size"`
}

func parseListLinksResponseForTest(t *testing.T, body []byte) listLinksResponseForTest {
	t.Helper()

	var response listLinksResponseForTest
	require.NoError(t, json.Unmarshal(body, &response), "body=%s", string(body))

	return response
}

func getRawCachedBody(t *testing.T, ctx context.Context, client valkey.Client, key string) ([]byte, bool) {
	t.Helper()

	body, err := client.Do(ctx, client.B().Get().Key(key).Build()).AsBytes()
	if valkey.IsValkeyNil(err) {
		return nil, false
	}

	require.NoError(t, err)

	return body, true
}

func getIndexMembers(t *testing.T, ctx context.Context, client valkey.Client, chatID int64) []string {
	t.Helper()

	members, err := client.Do(ctx, client.B().Smembers().Key(indexKeyForTest(chatID)).Build()).AsStrSlice()
	require.NoError(t, err)

	return members
}

func cacheKeyForTest(chatID int64, requestURI string) string {
	return fmt.Sprintf("links:{%d}:response:%s", chatID, requestURI)
}

func indexKeyForTest(chatID int64) string {
	return fmt.Sprintf("links:{%d}:keys", chatID)
}
