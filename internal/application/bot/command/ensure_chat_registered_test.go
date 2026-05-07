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

var errEnsureChatRegisteredFailed = errors.New("ensure chat registered failed")

func TestNewEnsureChatRegisteredHandler(t *testing.T) {
	t.Parallel()

	_, err := botcommand.NewEnsureChatRegisteredHandler(nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, ports.ErrScrapperGatewayNil)
}

func TestEnsureChatRegisteredHandlerHandle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		ensureErr error
		wantErr   error
	}{
		{name: "success"},
		{name: "ensure error", ensureErr: errEnsureChatRegisteredFailed, wantErr: errEnsureChatRegisteredFailed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			gateway := mocks.NewScrapperGateway(t)
			handler, err := botcommand.NewEnsureChatRegisteredHandler(gateway)
			require.NoError(t, err)

			cmd := botcommand.EnsureChatRegisteredCommand{ChatID: domain.ChatID(42)}
			gateway.EXPECT().EnsureChatRegistered(context.Background(), cmd.ChatID).Return(tt.ensureErr).Once()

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
