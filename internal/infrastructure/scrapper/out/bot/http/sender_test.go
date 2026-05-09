package bothttp_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts"
	bothttp "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/bot/http"
)

func TestSenderSendLinkUpdate(t *testing.T) {
	t.Parallel()

	var (
		gotMethod string
		gotPath   string
		gotBody   map[string]any
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path

		assert.NoError(t, json.NewDecoder(r.Body).Decode(&gotBody))

		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	sender, err := bothttp.NewSender(server.URL, 0)
	require.NoError(t, err)

	err = sender.SendLinkUpdate(context.Background(), ports.LinkUpdate{
		ID:      10,
		LinkURL: "https://github.com/user/repo",
		Message: "updated",
		ChatIDs: []domain.ChatID{1, 2},
	})
	require.NoError(t, err)

	assert.Equal(t, http.MethodPost, gotMethod)
	assert.Equal(t, "/updates", gotPath)
	assert.InDelta(t, float64(10), gotBody["linkId"], 0)
	assert.Equal(t, "https://github.com/user/repo", gotBody["linkUrl"])
	assert.Equal(t, "updated", gotBody["message"])
	assert.ElementsMatch(t, []any{float64(1), float64(2)}, gotBody["tgChatIds"])
}

func TestSenderSendLinkUpdateStatusError(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("boom"))
	}))
	defer server.Close()

	sender, err := bothttp.NewSender(server.URL, 0)
	require.NoError(t, err)

	err = sender.SendLinkUpdate(context.Background(), ports.LinkUpdate{
		ID:      10,
		LinkURL: "https://github.com/user/repo",
		Message: "updated",
		ChatIDs: []domain.ChatID{1},
	})
	require.Error(t, err)
	require.ErrorIs(t, err, bothttp.ErrUnexpectedStatus)
	assert.Contains(t, err.Error(), "status=500")
}

func TestSenderSendLinkUpdateValidationError(t *testing.T) {
	t.Parallel()

	sender, err := bothttp.NewSender("http://example.com", 0)
	require.NoError(t, err)

	err = sender.SendLinkUpdate(context.Background(), ports.LinkUpdate{
		ID:      10,
		LinkURL: "",
		Message: "updated",
		ChatIDs: []domain.ChatID{1},
	})
	require.Error(t, err)
	require.ErrorIs(t, err, contracts.ErrLinkUpdateURLRequired)
	assert.Contains(t, err.Error(), "validate link update event")
}
