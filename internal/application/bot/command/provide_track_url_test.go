//nolint:testpackage // tests use unexported helpers from command package.
package command

import (
	"context"
	"errors"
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

var (
	errRepoUpdateFailed = errors.New("repo update failed")
	errTransactorFailed = errors.New("transactor failed")
)

func TestProvideTrackURLHandlerCtor(t *testing.T) {
	t.Parallel()

	transactor := appmocks.NewTransactor(t)
	_, err := NewProvideTrackURLHandler(nil, transactor)
	require.Error(t, err)
	require.ErrorIs(t, err, ports.ErrTrackRepositoryNil)

	repo := portsmocks.NewTrackRepository(t)
	_, err = NewProvideTrackURLHandler(repo, nil)
	require.Error(t, err)
	require.ErrorIs(t, err, app.ErrTransactorNil)
}

func TestProvideTrackURLHandle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		inputURL      string
		sessionState  domain.TrackState
		updateErr     error
		transactorErr error
		wantErr       error
		wantSource    domain.LinkSource
		wantURL       string
	}{
		{
			name:         "github repo",
			inputURL:     "https://github.com/user/repo",
			sessionState: domain.TrackStateAwaitingURL,
			wantSource:   domain.LinkSourceGithubRepo,
			wantURL:      "https://github.com/user/repo",
		},
		{
			name:         "stackoverflow question",
			inputURL:     "https://stackoverflow.com/questions/123/title",
			sessionState: domain.TrackStateAwaitingURL,
			wantSource:   domain.LinkSourceStackOverflowQuestion,
			wantURL:      "https://stackoverflow.com/questions/123/title",
		},
		{
			name:         "invalid state",
			inputURL:     "https://github.com/user/repo",
			sessionState: domain.TrackStateIdle,
			wantErr:      ErrTrackStateAwaitingURLRequired,
		},
		{
			name:         "repository update error",
			inputURL:     "https://github.com/user/repo",
			sessionState: domain.TrackStateAwaitingURL,
			updateErr:    errRepoUpdateFailed,
			wantErr:      errRepoUpdateFailed,
		},
		{
			name:         "invalid scheme",
			inputURL:     "tbank://github.com/user/repo",
			sessionState: domain.TrackStateAwaitingURL,
			wantErr:      ErrTrackURLInvalid,
		},
		{
			name:         "unsupported host",
			inputURL:     "https://example.com/user/repo",
			sessionState: domain.TrackStateAwaitingURL,
			wantErr:      ErrTrackURLUnsupportedSource,
		},
		{
			name:          "tx error",
			inputURL:      "https://github.com/user/repo",
			sessionState:  domain.TrackStateAwaitingURL,
			transactorErr: errTransactorFailed,
			wantErr:       errTransactorFailed,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			repo := portsmocks.NewTrackRepository(t)
			transactor := appmocks.NewTransactor(t)
			h, err := NewProvideTrackURLHandler(repo, transactor)
			require.NoError(t, err)

			cmd := ProvideTrackURLCommand{
				ChatID: domain.ChatID(1),
				URL:    tt.inputURL,
			}

			if tt.transactorErr != nil {
				transactor.EXPECT().
					WithTx(mock.Anything, mock.Anything).
					Return(tt.transactorErr).
					Once()
			} else {
				transactor.EXPECT().
					WithTx(mock.Anything, mock.Anything).
					RunAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
						return fn(ctx)
					}).
					Once()
			}

			if tt.transactorErr == nil {
				repo.EXPECT().
					Update(mock.Anything, cmd.ChatID, mock.Anything).
					RunAndReturn(func(_ context.Context, _ domain.ChatID, mutate func(*domain.TrackSession) error) error {
						if tt.updateErr != nil {
							return tt.updateErr
						}

						session := domain.TrackSession{
							ChatID: cmd.ChatID,
							State:  tt.sessionState,
						}

						mutateErr := mutate(&session)

						if tt.wantErr != nil {
							if errors.Is(tt.wantErr, ErrTrackStateAwaitingURLRequired) ||
								errors.Is(tt.wantErr, ErrTrackURLInvalid) ||
								errors.Is(tt.wantErr, ErrTrackURLUnsupportedSource) {
								require.Error(t, mutateErr)
								assert.ErrorIs(t, mutateErr, tt.wantErr)

								return mutateErr
							}
						}

						require.NoError(t, mutateErr)
						assert.Equal(t, tt.wantURL, session.PendingURL)
						assert.Equal(t, domain.TrackStateAwaitingTags, session.State)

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
			assert.Equal(t, tt.wantSource, result.Source)
			assert.Equal(t, domain.TrackStateAwaitingTags, result.NewState)
			assert.Equal(t, tt.wantURL, result.URL)
		})
	}
}

func TestValidateTrackURLAndDetectSource(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		in         string
		wantErr    error
		wantSource domain.LinkSource
	}{
		{name: "github", in: "https://github.com/a/b", wantSource: domain.LinkSourceGithubRepo},
		{name: "stackoverflow", in: "https://stackoverflow.com/questions/42/x", wantSource: domain.LinkSourceStackOverflowQuestion},
		{name: "empty", in: "   ", wantErr: ErrTrackURLInvalid},
		{name: "github bad path", in: "https://github.com/user", wantErr: ErrTrackURLUnsupportedSource},
		{name: "stackoverflow bad path", in: "https://stackoverflow.com/questions/x/y", wantErr: ErrTrackURLUnsupportedSource},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, source, err := validateTrackURLAndDetectSource(tt.in)
			if tt.wantErr != nil {
				require.Error(t, err)
				assert.ErrorIs(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.wantSource, source)
		})
	}
}
