package command_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/command"
	commandmocks "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/command/mocks"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/ports"
	portsmocks "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/ports/mocks"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

func TestNewProcessTrackInputHandler(t *testing.T) {
	t.Parallel()

	repository := portsmocks.NewTrackRepository(t)
	provideURL := commandmocks.NewProcessTrackInputProvideURLUseCase(t)
	provideTags := commandmocks.NewProcessTrackInputProvideTagsUseCase(t)

	_, err := command.NewProcessTrackInputHandler(nil, provideURL, provideTags)
	require.Error(t, err)
	require.ErrorIs(t, err, command.ErrProcessTrackInputRepositoryNil)

	_, err = command.NewProcessTrackInputHandler(repository, nil, provideTags)
	require.Error(t, err)
	require.ErrorIs(t, err, command.ErrProcessTrackInputProvideURLNil)

	_, err = command.NewProcessTrackInputHandler(repository, provideURL, nil)
	require.Error(t, err)
	require.ErrorIs(t, err, command.ErrProcessTrackInputProvideTagsNil)
}

func TestProcessTrackInputHandlerHandle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		session domain.TrackSession
		text    string
		values  []string
		prepare func(
			provideURL *commandmocks.ProcessTrackInputProvideURLUseCase,
			provideTags *commandmocks.ProcessTrackInputProvideTagsUseCase,
		)
		wantStatus command.ProcessTrackInputStatus
		wantErr    error
	}{
		{
			name: "awaiting url success",
			session: domain.TrackSession{
				State: domain.TrackStateAwaitingURL,
			},
			text:   "https://github.com/user/repo",
			values: []string{"x"},
			prepare: func(
				provideURL *commandmocks.ProcessTrackInputProvideURLUseCase,
				_ *commandmocks.ProcessTrackInputProvideTagsUseCase,
			) {
				provideURL.EXPECT().
					Handle(mock.Anything, command.ProvideTrackURLCommand{
						ChatID: domain.ChatID(77),
						URL:    "https://github.com/user/repo",
					}).
					Return(command.ProvideTrackURLResult{}, nil).
					Once()
			},
			wantStatus: command.ProcessTrackInputStatusAwaitingTags,
		},
		{
			name: "awaiting url invalid url",
			session: domain.TrackSession{
				State: domain.TrackStateAwaitingURL,
			},
			text: "tbank://github.com/user/repo",
			prepare: func(
				provideURL *commandmocks.ProcessTrackInputProvideURLUseCase,
				_ *commandmocks.ProcessTrackInputProvideTagsUseCase,
			) {
				provideURL.EXPECT().
					Handle(mock.Anything, mock.AnythingOfType("command.ProvideTrackURLCommand")).
					Return(command.ProvideTrackURLResult{}, command.ErrTrackURLInvalid).
					Once()
			},
			wantStatus: command.ProcessTrackInputStatusURLInvalid,
		},
		{
			name: "awaiting tags success",
			session: domain.TrackSession{
				State: domain.TrackStateAwaitingTags,
			},
			text:   "work,study",
			values: []string{"work", "study"},
			prepare: func(
				_ *commandmocks.ProcessTrackInputProvideURLUseCase,
				provideTags *commandmocks.ProcessTrackInputProvideTagsUseCase,
			) {
				provideTags.EXPECT().
					Handle(mock.Anything, command.ProvideTrackTagsCommand{
						ChatID: domain.ChatID(77),
						Tags:   []string{"work", "study"},
					}).
					Return(command.ProvideTrackTagsResult{}, nil).
					Once()
			},
			wantStatus: command.ProcessTrackInputStatusCompleted,
		},
		{
			name: "awaiting tags invalid",
			session: domain.TrackSession{
				State: domain.TrackStateAwaitingTags,
			},
			text:   "work",
			values: []string{"work"},
			prepare: func(
				_ *commandmocks.ProcessTrackInputProvideURLUseCase,
				provideTags *commandmocks.ProcessTrackInputProvideTagsUseCase,
			) {
				provideTags.EXPECT().
					Handle(mock.Anything, mock.AnythingOfType("command.ProvideTrackTagsCommand")).
					Return(command.ProvideTrackTagsResult{}, command.ErrTrackTagTooLong).
					Once()
			},
			wantStatus: command.ProcessTrackInputStatusTagsInvalid,
		},
		{
			name: "awaiting tags duplicate",
			session: domain.TrackSession{
				State: domain.TrackStateAwaitingTags,
			},
			text:   "work",
			values: []string{"work"},
			prepare: func(
				_ *commandmocks.ProcessTrackInputProvideURLUseCase,
				provideTags *commandmocks.ProcessTrackInputProvideTagsUseCase,
			) {
				provideTags.EXPECT().
					Handle(mock.Anything, mock.AnythingOfType("command.ProvideTrackTagsCommand")).
					Return(command.ProvideTrackTagsResult{}, command.ErrLinkAlreadyTracked).
					Once()
			},
			wantStatus: command.ProcessTrackInputStatusDuplicateLink,
		},
		{
			name: "awaiting tags chat not found",
			session: domain.TrackSession{
				State: domain.TrackStateAwaitingTags,
			},
			text:   "work",
			values: []string{"work"},
			prepare: func(
				_ *commandmocks.ProcessTrackInputProvideURLUseCase,
				provideTags *commandmocks.ProcessTrackInputProvideTagsUseCase,
			) {
				provideTags.EXPECT().
					Handle(mock.Anything, mock.AnythingOfType("command.ProvideTrackTagsCommand")).
					Return(command.ProvideTrackTagsResult{}, ports.ErrChatNotFound).
					Once()
			},
			wantStatus: command.ProcessTrackInputStatusChatNotRegistered,
		},
		{
			name: "awaiting tags resource not found",
			session: domain.TrackSession{
				State: domain.TrackStateAwaitingTags,
			},
			text:   "work",
			values: []string{"work"},
			prepare: func(
				_ *commandmocks.ProcessTrackInputProvideURLUseCase,
				provideTags *commandmocks.ProcessTrackInputProvideTagsUseCase,
			) {
				provideTags.EXPECT().
					Handle(mock.Anything, mock.AnythingOfType("command.ProvideTrackTagsCommand")).
					Return(command.ProvideTrackTagsResult{}, ports.ErrLinkNotFound).
					Once()
			},
			wantStatus: command.ProcessTrackInputStatusURLInvalid,
		},
		{
			name: "idle no active flow",
			session: domain.TrackSession{
				State: domain.TrackStateIdle,
			},
			text:       "any",
			wantStatus: command.ProcessTrackInputStatusNoActiveFlow,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			repository := portsmocks.NewTrackRepository(t)
			provideURL := commandmocks.NewProcessTrackInputProvideURLUseCase(t)
			provideTags := commandmocks.NewProcessTrackInputProvideTagsUseCase(t)

			h, err := command.NewProcessTrackInputHandler(repository, provideURL, provideTags)
			require.NoError(t, err)

			repository.EXPECT().
				Get(mock.Anything, domain.ChatID(77)).
				Return(tt.session, nil).
				Once()

			if tt.prepare != nil {
				tt.prepare(provideURL, provideTags)
			}

			result, err := h.Handle(context.Background(), command.ProcessTrackInputCommand{
				ChatID: domain.ChatID(77),
				Text:   tt.text,
				Values: tt.values,
			})
			if tt.wantErr != nil {
				require.Error(t, err)
				assert.ErrorIs(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.wantStatus, result.Status)
		})
	}
}
