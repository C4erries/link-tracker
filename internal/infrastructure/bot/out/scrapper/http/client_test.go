package scrapperhttp_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	scrapperhttp "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/out/scrapper/http"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/transporterrors"
)

func TestNewGateway(t *testing.T) {
	t.Parallel()

	_, err := scrapperhttp.NewGateway("", time.Second)
	require.Error(t, err)
	assert.ErrorIs(t, err, scrapperhttp.ErrBaseURLInvalid)
}

func TestGatewayAddLink(t *testing.T) {
	t.Parallel()

	t.Run("success", func(t *testing.T) {
		t.Parallel()

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodPost, r.Method)
			assert.Equal(t, "/links", r.URL.Path)
			assert.Equal(t, "1", r.Header.Get("Tg-Chat-Id"))
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"id":1,"url":"https://github.com/user/repo","tags":["work"]}`))
		}))
		defer server.Close()

		gateway, err := scrapperhttp.NewGateway(server.URL, time.Second)
		require.NoError(t, err)

		err = gateway.AddLink(context.Background(), domain.ChatID(1), "https://github.com/user/repo", []string{"work"})
		require.NoError(t, err)
	})

	t.Run("duplicate", func(t *testing.T) {
		t.Parallel()

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"code":"` + transporterrors.ScrapperCodeLinkAlreadyTracked + `","description":"duplicate"}`))
		}))
		defer server.Close()

		gateway, err := scrapperhttp.NewGateway(server.URL, time.Second)
		require.NoError(t, err)

		err = gateway.AddLink(context.Background(), domain.ChatID(1), "https://github.com/user/repo", nil)
		require.Error(t, err)
		assert.ErrorIs(t, err, ports.ErrLinkAlreadyTracked)
	})

	t.Run("chat not found", func(t *testing.T) {
		t.Parallel()

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"code":"` + transporterrors.ScrapperCodeChatNotFound + `","description":"ignore this text"}`))
		}))
		defer server.Close()

		gateway, err := scrapperhttp.NewGateway(server.URL, time.Second)
		require.NoError(t, err)

		err = gateway.AddLink(context.Background(), domain.ChatID(1), "https://github.com/user/repo", nil)
		require.Error(t, err)
		assert.ErrorIs(t, err, ports.ErrChatNotFound)
	})

	t.Run("link not found", func(t *testing.T) {
		t.Parallel()

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"code":"` + transporterrors.ScrapperCodeLinkNotFound + `","description":"ignore this text too"}`))
		}))
		defer server.Close()

		gateway, err := scrapperhttp.NewGateway(server.URL, time.Second)
		require.NoError(t, err)

		err = gateway.AddLink(context.Background(), domain.ChatID(1), "https://github.com/user/repo", nil)
		require.Error(t, err)
		assert.ErrorIs(t, err, ports.ErrLinkNotFound)
	})
}

func TestGatewayRemoveLink(t *testing.T) {
	t.Parallel()

	t.Run("success", func(t *testing.T) {
		t.Parallel()

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodDelete, r.Method)
			assert.Equal(t, "/links", r.URL.Path)
			assert.Equal(t, "2", r.Header.Get("Tg-Chat-Id"))
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"id":1,"url":"https://github.com/user/repo","tags":[]}`))
		}))
		defer server.Close()

		gateway, err := scrapperhttp.NewGateway(server.URL, time.Second)
		require.NoError(t, err)

		err = gateway.RemoveLink(context.Background(), domain.ChatID(2), "https://github.com/user/repo")
		require.NoError(t, err)
	})

	t.Run("chat not found", func(t *testing.T) {
		t.Parallel()

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"code":"` + transporterrors.ScrapperCodeChatNotFound + `","description":"something else"}`))
		}))
		defer server.Close()

		gateway, err := scrapperhttp.NewGateway(server.URL, time.Second)
		require.NoError(t, err)

		err = gateway.RemoveLink(context.Background(), domain.ChatID(2), "https://github.com/user/repo")
		require.Error(t, err)
		assert.ErrorIs(t, err, ports.ErrChatNotFound)
	})

	t.Run("link not found", func(t *testing.T) {
		t.Parallel()

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"code":"` + transporterrors.ScrapperCodeLinkNotFound + `","description":"something else"}`))
		}))
		defer server.Close()

		gateway, err := scrapperhttp.NewGateway(server.URL, time.Second)
		require.NoError(t, err)

		err = gateway.RemoveLink(context.Background(), domain.ChatID(2), "https://github.com/user/repo")
		require.Error(t, err)
		assert.ErrorIs(t, err, ports.ErrLinkNotTracked)
	})
}

func TestGatewayListTrackedLinks(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/links", r.URL.Path)
		assert.Equal(t, "3", r.Header.Get("Tg-Chat-Id"))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"links":[
				{"id":1,"url":"https://github.com/user/repo","tags":["work","go"]},
				{"id":2,"url":"https://stackoverflow.com/questions/123/q","tags":["study"]}
			],
			"size":2
		}`))
	}))
	defer server.Close()

	gateway, err := scrapperhttp.NewGateway(server.URL, time.Second)
	require.NoError(t, err)

	tag := "work"
	result, err := gateway.ListTrackedLinks(context.Background(), domain.ChatID(3), &tag)
	require.NoError(t, err)
	require.Len(t, result.Links, 1)
	assert.Equal(t, int64(1), result.Links[0].ID)
	assert.Equal(t, int32(1), result.Size)
}

func TestGatewayRegisterChat(t *testing.T) {
	t.Parallel()

	t.Run("success", func(t *testing.T) {
		t.Parallel()

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodPost, r.Method)
			assert.Equal(t, "/tg-chat/42", r.URL.Path)
			w.WriteHeader(http.StatusOK)
		}))
		defer server.Close()

		gateway, err := scrapperhttp.NewGateway(server.URL, time.Second)
		require.NoError(t, err)

		err = gateway.RegisterChat(context.Background(), domain.ChatID(42))
		require.NoError(t, err)
	})

	t.Run("already exists treated as success", func(t *testing.T) {
		t.Parallel()

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodPost, r.Method)
			assert.Equal(t, "/tg-chat/42", r.URL.Path)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"code":"` + transporterrors.ScrapperCodeChatAlreadyExists + `","description":"chat already exists"}`))
		}))
		defer server.Close()

		gateway, err := scrapperhttp.NewGateway(server.URL, time.Second)
		require.NoError(t, err)

		err = gateway.RegisterChat(context.Background(), domain.ChatID(42))
		require.NoError(t, err)
	})
}

func TestGatewayEnsureChatRegistered(t *testing.T) {
	t.Parallel()

	t.Run("chat exists", func(t *testing.T) {
		t.Parallel()

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodGet, r.Method)
			assert.Equal(t, "/links", r.URL.Path)
			assert.Equal(t, "42", r.Header.Get("Tg-Chat-Id"))
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"links":[],"size":0}`))
		}))
		defer server.Close()

		gateway, err := scrapperhttp.NewGateway(server.URL, time.Second)
		require.NoError(t, err)

		err = gateway.EnsureChatRegistered(context.Background(), domain.ChatID(42))
		require.NoError(t, err)
	})

	t.Run("chat not found", func(t *testing.T) {
		t.Parallel()

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodGet, r.Method)
			assert.Equal(t, "/links", r.URL.Path)
			assert.Equal(t, "42", r.Header.Get("Tg-Chat-Id"))
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"code":"` + transporterrors.ScrapperCodeChatNotFound + `","description":"chat not found"}`))
		}))
		defer server.Close()

		gateway, err := scrapperhttp.NewGateway(server.URL, time.Second)
		require.NoError(t, err)

		err = gateway.EnsureChatRegistered(context.Background(), domain.ChatID(42))
		require.Error(t, err)
		assert.ErrorIs(t, err, ports.ErrChatNotFound)
	})
}
