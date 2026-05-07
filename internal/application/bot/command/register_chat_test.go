package command_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	botcommand "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/command"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/ports/mocks"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

var errRegisterChatFailed = errors.New("register chat failed")

func TestNewRegisterChatHandler(t *testing.T) {
	t.Parallel()

	_, err := botcommand.NewRegisterChatHandler(nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, ports.ErrScrapperGatewayNil)
}

func TestRegisterChatHandlerHandle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		registerErr error
		wantErr     error
	}{
		{name: "success"},
		{name: "register error", registerErr: errRegisterChatFailed, wantErr: errRegisterChatFailed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			gateway := mocks.NewScrapperGateway(t)
			handler, err := botcommand.NewRegisterChatHandler(gateway)
			require.NoError(t, err)

			cmd := botcommand.RegisterChatCommand{ChatID: domain.ChatID(42)}
			gateway.EXPECT().RegisterChat(context.Background(), cmd.ChatID).Return(tt.registerErr).Once()

			err = handler.Handle(context.Background(), cmd)
			if tt.wantErr != nil {
				require.Error(t, err)
				assert.ErrorIs(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
		})
	}
}
