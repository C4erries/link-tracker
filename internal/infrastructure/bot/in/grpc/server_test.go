package grpcin_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	botv1 "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/gen/go/grpc/bot/v1"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/command"
	grpcin "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/grpc"
)

type notifyLinkUpdateUseCaseFunc func(context.Context, command.NotifyLinkUpdateCommand) error

func (f notifyLinkUpdateUseCaseFunc) Handle(ctx context.Context, cmd command.NotifyLinkUpdateCommand) error {
	return f(ctx, cmd)
}

func TestServerSendLinkUpdate(t *testing.T) {
	t.Parallel()

	t.Run("maps valid request to use case", func(t *testing.T) {
		t.Parallel()

		var received command.NotifyLinkUpdateCommand

		server, err := grpcin.NewServer(notifyLinkUpdateUseCaseFunc(func(_ context.Context, cmd command.NotifyLinkUpdateCommand) error {
			received = cmd
			return nil
		}))
		require.NoError(t, err)

		resp, err := server.SendLinkUpdate(context.Background(), &botv1.SendLinkUpdateRequest{
			LinkId:    1,
			LinkUrl:   "https://github.com/user/repo",
			Message:   "updated",
			TgChatIds: []int64{1, 2},
		})
		require.NoError(t, err)
		require.NotNil(t, resp)
		assert.Equal(t, "updated", received.Message)
		assert.Len(t, received.ChatIDs, 2)
	})

	t.Run("invalid request returns invalid argument", func(t *testing.T) {
		t.Parallel()

		server, err := grpcin.NewServer(notifyLinkUpdateUseCaseFunc(func(context.Context, command.NotifyLinkUpdateCommand) error {
			return nil
		}))
		require.NoError(t, err)

		_, err = server.SendLinkUpdate(context.Background(), &botv1.SendLinkUpdateRequest{
			LinkId:    1,
			Message:   "updated",
			TgChatIds: []int64{1},
		})
		require.Error(t, err)
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
	})

	t.Run("use case validation error maps to invalid argument", func(t *testing.T) {
		t.Parallel()

		server, err := grpcin.NewServer(notifyLinkUpdateUseCaseFunc(func(context.Context, command.NotifyLinkUpdateCommand) error {
			return command.ErrLinkUpdateMessageRequired
		}))
		require.NoError(t, err)

		_, err = server.SendLinkUpdate(context.Background(), &botv1.SendLinkUpdateRequest{
			LinkId:    1,
			LinkUrl:   "https://github.com/user/repo",
			Message:   "updated",
			TgChatIds: []int64{1},
		})
		require.Error(t, err)
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
	})
}
