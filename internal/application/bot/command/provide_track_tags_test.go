//nolint:testpackage // tests use unexported constants from command package.
package command

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	app "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/ports"
	portsmocks "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/ports/mocks"
	appmocks "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/mocks"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

var errTagsUpdateFailed = errors.New("update failed")

func TestProvideTrackTagsHandlerCtor(t *testing.T) {
	t.Parallel()

	repo := portsmocks.NewTrackRepository(t)
	transactor := appmocks.NewTransactor(t)
	scrapperGateway := portsmocks.NewScrapperGateway(t)

	_, err := NewProvideTrackTagsHandler(transactor, nil, scrapperGateway)
	require.Error(t, err)
	require.ErrorIs(t, err, ports.ErrTrackRepositoryNil)

	_, err = NewProvideTrackTagsHandler(nil, repo, scrapperGateway)
	require.Error(t, err)
	require.ErrorIs(t, err, app.ErrTransactorNil)

	_, err = NewProvideTrackTagsHandler(transactor, repo, nil)
	require.Error(t, err)
	require.ErrorIs(t, err, ports.ErrScrapperGatewayNil)
}

func TestProvideTrackTagsHandlerHandle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		session     domain.TrackSession
		inputTags   []string
		firstErr    error
		gatewayErr  error
		resetErr    error
		wantErr     error
		wantTags    []string
		expectReset bool
	}{
		{
			name: "success with normalization",
			session: domain.TrackSession{
				State:      domain.TrackStateAwaitingTags,
				PendingURL: "https://github.com/user/repo",
			},
			inputTags:   []string{" Work ", "work", "", "Doc"},
			wantTags:    []string{"work", "doc"},
			expectReset: true,
		},
		{
			name: "invalid state",
			session: domain.TrackSession{
				State:      domain.TrackStateIdle,
				PendingURL: "https://github.com/user/repo",
			},
			inputTags: []string{"x"},
			wantErr:   ErrTrackStateAwaitingTagsRequired,
		},
		{
			name: "pending url empty",
			session: domain.TrackSession{
				State:      domain.TrackStateAwaitingTags,
				PendingURL: "",
			},
			inputTags: []string{"x"},
			wantErr:   ErrTrackPendingURLEmpty,
		},
		{
			name: "repository update error",
			session: domain.TrackSession{
				State:      domain.TrackStateAwaitingTags,
				PendingURL: "https://github.com/user/repo",
			},
			inputTags: []string{"x"},
			firstErr:  errTagsUpdateFailed,
			wantErr:   errTagsUpdateFailed,
		},
		{
			name: "tag too long",
			session: domain.TrackSession{
				State:      domain.TrackStateAwaitingTags,
				PendingURL: "https://github.com/user/repo",
			},
			inputTags: []string{strings.Repeat("a", maxTrackTagLen+1)},
			wantErr:   ErrTrackTagTooLong,
		},
		{
			name: "duplicate link",
			session: domain.TrackSession{
				State:      domain.TrackStateAwaitingTags,
				PendingURL: "https://github.com/user/repo",
			},
			inputTags:  []string{"work"},
			gatewayErr: ports.ErrLinkAlreadyTracked,
			wantErr:    ErrLinkAlreadyTracked,
			wantTags:   []string{"work"},
		},
		{
			name: "chat not found",
			session: domain.TrackSession{
				State:      domain.TrackStateAwaitingTags,
				PendingURL: "https://github.com/user/repo",
			},
			inputTags:  []string{"work"},
			gatewayErr: ports.ErrChatNotFound,
			wantErr:    ports.ErrChatNotFound,
			wantTags:   []string{"work"},
		},
		{
			name: "reset error",
			session: domain.TrackSession{
				State:      domain.TrackStateAwaitingTags,
				PendingURL: "https://github.com/user/repo",
			},
			inputTags:   []string{"work"},
			resetErr:    errTagsUpdateFailed,
			wantErr:     errTagsUpdateFailed,
			wantTags:    []string{"work"},
			expectReset: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			repo := portsmocks.NewTrackRepository(t)
			transactor := appmocks.NewTransactor(t)
			scrapperGateway := portsmocks.NewScrapperGateway(t)

			h, err := NewProvideTrackTagsHandler(transactor, repo, scrapperGateway)
			require.NoError(t, err)

			cmd := ProvideTrackTagsCommand{
				ChatID: domain.ChatID(1),
				Tags:   tt.inputTags,
			}

			repo.EXPECT().
				Update(mock.Anything, cmd.ChatID, mock.Anything).
				RunAndReturn(func(_ context.Context, _ domain.ChatID, mutate func(*domain.TrackSession) error) error {
					if tt.firstErr != nil {
						return tt.firstErr
					}

					session := tt.session
					session.ChatID = cmd.ChatID

					mutateErr := mutate(&session)
					if tt.wantErr != nil &&
						(errors.Is(tt.wantErr, ErrTrackStateAwaitingTagsRequired) ||
							errors.Is(tt.wantErr, ErrTrackPendingURLEmpty) ||
							errors.Is(tt.wantErr, ErrTrackTagTooLong)) {
						require.Error(t, mutateErr)
						assert.ErrorIs(t, mutateErr, tt.wantErr)

						return mutateErr
					}

					require.NoError(t, mutateErr)
					assert.Equal(t, tt.session.State, session.State)
					assert.Equal(t, tt.session.PendingURL, session.PendingURL)
					assert.Nil(t, session.PendingTags)

					return nil
				}).
				Once()

			if tt.firstErr == nil && !errors.Is(tt.wantErr, ErrTrackStateAwaitingTagsRequired) &&
				!errors.Is(tt.wantErr, ErrTrackPendingURLEmpty) && !errors.Is(tt.wantErr, ErrTrackTagTooLong) {
				transactor.EXPECT().WithTx(mock.Anything, mock.Anything).RunAndReturn(
					func(ctx context.Context, fn func(context.Context) error) error {
						return fn(ctx)
					},
				).Once()

				scrapperGateway.EXPECT().
					AddLink(mock.Anything, cmd.ChatID, tt.session.PendingURL, tt.wantTags).
					Return(tt.gatewayErr).
					Once()
			}

			if tt.expectReset && tt.gatewayErr == nil {
				repo.EXPECT().
					Update(mock.Anything, cmd.ChatID, mock.Anything).
					RunAndReturn(func(_ context.Context, _ domain.ChatID, mutate func(*domain.TrackSession) error) error {
						session := domain.TrackSession{
							ChatID:      cmd.ChatID,
							State:       domain.TrackStateAwaitingTags,
							PendingURL:  tt.session.PendingURL,
							PendingTags: tt.wantTags,
						}

						mutateErr := mutate(&session)

						if tt.resetErr != nil {
							return tt.resetErr
						}

						require.NoError(t, mutateErr)
						assert.Equal(t, domain.TrackStateIdle, session.State)
						assert.Empty(t, session.PendingURL)
						assert.Nil(t, session.PendingTags)

						return nil
					}).
					Once()
			}

			result, err := h.Handle(context.Background(), cmd)
			if tt.wantErr != nil {
				require.Error(t, err)
				assert.ErrorIs(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, domain.TrackStateIdle, result.NewState)
		})
	}
}
