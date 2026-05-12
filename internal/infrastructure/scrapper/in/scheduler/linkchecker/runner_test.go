package linkchecker_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/command"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/in/scheduler/linkchecker"
)

type linkCheckerUseCaseFunc func(
	context.Context,
	command.CheckLinkUpdatesCommand,
) (command.CheckLinkUpdatesResult, error)

func (f linkCheckerUseCaseFunc) Handle(
	ctx context.Context,
	cmd command.CheckLinkUpdatesCommand,
) (command.CheckLinkUpdatesResult, error) {
	return f(ctx, cmd)
}

func TestNewRunner(t *testing.T) {
	t.Parallel()

	testUseCase := linkCheckerUseCaseFunc(
		func(_ context.Context, _ command.CheckLinkUpdatesCommand) (command.CheckLinkUpdatesResult, error) {
			return command.CheckLinkUpdatesResult{}, nil
		},
	)

	t.Run("success", func(t *testing.T) {
		t.Parallel()

		runner, err := linkchecker.NewRunner(newTestLogger(), testUseCase, time.Second, 500, 4)
		require.NoError(t, err)
		require.NotNil(t, runner)
	})

	t.Run("logger is nil", func(t *testing.T) {
		t.Parallel()

		runner, err := linkchecker.NewRunner(nil, testUseCase, time.Second, 500, 4)
		require.Error(t, err)
		require.Nil(t, runner)
		assert.ErrorIs(t, err, linkchecker.ErrLoggerNil)
	})

	t.Run("use case is nil", func(t *testing.T) {
		t.Parallel()

		runner, err := linkchecker.NewRunner(newTestLogger(), nil, time.Second, 500, 4)
		require.Error(t, err)
		require.Nil(t, runner)
		assert.ErrorIs(t, err, linkchecker.ErrLinkCheckerUseCaseNil)
	})

	t.Run("interval is invalid", func(t *testing.T) {
		t.Parallel()

		runner, err := linkchecker.NewRunner(newTestLogger(), testUseCase, 0, 500, 4)
		require.Error(t, err)
		require.Nil(t, runner)
		assert.ErrorIs(t, err, linkchecker.ErrLinkCheckerScheduleInterval)
	})

	t.Run("interval is too short", func(t *testing.T) {
		t.Parallel()

		runner, err := linkchecker.NewRunner(newTestLogger(), testUseCase, 500*time.Millisecond, 500, 4)
		require.Error(t, err)
		require.Nil(t, runner)
		assert.ErrorIs(t, err, linkchecker.ErrLinkCheckerScheduleInterval)
	})

	t.Run("batch size is invalid", func(t *testing.T) {
		t.Parallel()

		runner, err := linkchecker.NewRunner(newTestLogger(), testUseCase, time.Second, 0, 4)
		require.Error(t, err)
		require.Nil(t, runner)
		assert.ErrorIs(t, err, linkchecker.ErrLinkCheckerBatchSizeInvalid)
	})

	t.Run("workers is invalid", func(t *testing.T) {
		t.Parallel()

		runner, err := linkchecker.NewRunner(newTestLogger(), testUseCase, time.Second, 500, 0)
		require.Error(t, err)
		require.Nil(t, runner)
		assert.ErrorIs(t, err, linkchecker.ErrLinkCheckerWorkersInvalid)
	})
}

func TestRunnerRunOnce(t *testing.T) {
	t.Parallel()

	var (
		called          bool
		receivedCommand command.CheckLinkUpdatesCommand
	)

	testUseCase := linkCheckerUseCaseFunc(
		func(_ context.Context, cmd command.CheckLinkUpdatesCommand) (command.CheckLinkUpdatesResult, error) {
			called = true
			receivedCommand = cmd

			return command.CheckLinkUpdatesResult{
				CheckedLinks: 1,
				SentUpdates:  0,
			}, nil
		},
	)

	runner, err := linkchecker.NewRunner(newTestLogger(), testUseCase, time.Hour, 500, 6)
	require.NoError(t, err)

	err = runner.RunOnce(context.Background())
	require.NoError(t, err)

	require.True(t, called)
	assert.Equal(t, uint64(500), receivedCommand.BatchSize)
	assert.Equal(t, 6, receivedCommand.Workers)
}

func newTestLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}
