package command_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/command"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/ports"
	portsmocks "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/ports/mocks"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

var errUntrackRemoveFailed = errors.New("remove failed")

func TestUntrackHandlerCtor(t *testing.T) {
	t.Parallel()

	_, err := command.NewUntrackHandler(nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, ports.ErrScrapperGatewayNil)
}

func TestUntrackHandlerHandle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		removeErr error
		wantErr   error
	}{
		{name: "success"},
		{name: "remove error", removeErr: errUntrackRemoveFailed, wantErr: errUntrackRemoveFailed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			gateway := portsmocks.NewScrapperGateway(t)

			h, err := command.NewUntrackHandler(gateway)
			require.NoError(t, err)

			cmd := command.UntrackCommand{ChatID: domain.ChatID(1), URL: "https://github.com/user/repo"}
			gateway.EXPECT().RemoveLink(mock.Anything, cmd.ChatID, cmd.URL).Return(tt.removeErr).Once()

			err = h.Handle(context.Background(), cmd)
			if tt.wantErr != nil {
				require.Error(t, err)
				assert.ErrorIs(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
		})
	}
}
