package command_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	app "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/command"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/ports"
	portsmocks "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/ports/mocks"
	appmocks "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/mocks"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

var errStartTrackUpdate = errors.New("update failed")

func TestStartTrackHandlerCtor(t *testing.T) {
	t.Parallel()

	transactor := appmocks.NewTransactor(t)
	_, err := command.NewStartTrackHandler(nil, transactor)
	require.Error(t, err)
	require.ErrorIs(t, err, ports.ErrTrackRepositoryNil)

	repo := portsmocks.NewTrackRepository(t)
	_, err = command.NewStartTrackHandler(repo, nil)
	require.Error(t, err)
	require.ErrorIs(t, err, app.ErrTransactorNil)
}

func TestStartTrackHandlerHandle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		repoErr error
		wantErr error
	}{
		{name: "success"},
		{name: "update error", repoErr: errStartTrackUpdate, wantErr: errStartTrackUpdate},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			repo := portsmocks.NewTrackRepository(t)
			transactor := appmocks.NewTransactor(t)
			h, err := command.NewStartTrackHandler(repo, transactor)
			require.NoError(t, err)

			cmd := command.StartTrackCommand{ChatID: domain.ChatID(1)}

			transactor.EXPECT().WithTx(mock.Anything, mock.Anything).RunAndReturn(
				func(ctx context.Context, fn func(context.Context) error) error {
					return fn(ctx)
				},
			).Once()

			repo.EXPECT().
				Update(mock.Anything, cmd.ChatID, mock.Anything).
				RunAndReturn(func(_ context.Context, _ domain.ChatID, mutate func(*domain.TrackSession) error) error {
					if tt.repoErr != nil {
						return tt.repoErr
					}

					session := domain.TrackSession{
						ChatID:      cmd.ChatID,
						State:       domain.TrackStateIdle,
						PendingURL:  "https://github.com/user/repo",
						PendingTags: []string{"old"},
					}

					mutateErr := mutate(&session)
					require.NoError(t, mutateErr)
					assert.Equal(t, domain.TrackStateAwaitingURL, session.State)
					assert.Empty(t, session.PendingURL)
					assert.Nil(t, session.PendingTags)

					return nil
				}).
				Once()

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
