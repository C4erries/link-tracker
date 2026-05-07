package httpin_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/command"
	httpin "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/http"
	httpmocks "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/http/mocks"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram/testtools"
)

func TestUpdatesHandlerServeHTTP(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		body       string
		wantStatus int
		expectCall bool
	}{
		{
			name:       "valid request returns 200",
			body:       `{"id":1,"url":"https://github.com/user/repo","description":"updated","tgChatIds":[1,2]}`,
			wantStatus: http.StatusOK,
			expectCall: true,
		},
		{
			name:       "invalid request returns 400",
			body:       `{"id":1,"description":"updated","tgChatIds":[1,2]}`,
			wantStatus: http.StatusBadRequest,
			expectCall: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			useCase := httpmocks.NewNotifyLinkUpdateUseCase(t)
			if tt.expectCall {
				useCase.EXPECT().
					Handle(mock.Anything, mock.AnythingOfType("command.NotifyLinkUpdateCommand")).
					Return(nil).
					Once()
			}

			handler, err := httpin.NewUpdatesHandler(testtools.NewTestLogger(), useCase)
			require.NoError(t, err)

			req := httptest.NewRequest(http.MethodPost, "/updates", bytes.NewBufferString(tt.body))
			req.Header.Set("Content-Type", "application/json")

			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)

			assert.Equal(t, tt.wantStatus, rr.Code)
		})
	}
}

func TestUpdatesHandlerServeHTTP_UseCaseErrorReturns500(t *testing.T) {
	t.Parallel()

	useCase := httpmocks.NewNotifyLinkUpdateUseCase(t)
	useCase.EXPECT().
		Handle(mock.Anything, mock.MatchedBy(func(cmd command.NotifyLinkUpdateCommand) bool {
			return cmd.ID == 1 &&
				cmd.URL == "https://github.com/user/repo" &&
				cmd.Description == "updated" &&
				len(cmd.ChatIDs) == 2
		})).
		Return(assert.AnError).
		Once()

	handler, err := httpin.NewUpdatesHandler(testtools.NewTestLogger(), useCase)
	require.NoError(t, err)

	req := httptest.NewRequest(
		http.MethodPost,
		"/updates",
		bytes.NewBufferString(`{"id":1,"url":"https://github.com/user/repo","description":"updated","tgChatIds":[1,2]}`),
	)
	req.Header.Set("Content-Type", "application/json")

	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusInternalServerError, rr.Code)
}
