package gocronscheduler_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/command"
	gocronscheduler "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/in/scheduler/gocron"
)

type checkLinkUpdatesUseCaseFunc func(
	context.Context,
	command.CheckLinkUpdatesCommand,
) (command.CheckLinkUpdatesResult, error)

func (f checkLinkUpdatesUseCaseFunc) Handle(
	ctx context.Context,
	cmd command.CheckLinkUpdatesCommand,
) (command.CheckLinkUpdatesResult, error) {
	return f(ctx, cmd)
}

func TestNewRunner(t *testing.T) {
	t.Parallel()

	testUseCase := checkLinkUpdatesUseCaseFunc(
		func(_ context.Context, _ command.CheckLinkUpdatesCommand) (command.CheckLinkUpdatesResult, error) {
			return command.CheckLinkUpdatesResult{}, nil
		},
	)

	t.Run("success", func(t *testing.T) {
		t.Parallel()

		runner, err := gocronscheduler.NewRunner(newTestLogger(), testUseCase, time.Second, 500, 4)
		require.NoError(t, err)
		require.NotNil(t, runner)
	})

	t.Run("logger is nil", func(t *testing.T) {
		t.Parallel()

		runner, err := gocronscheduler.NewRunner(nil, testUseCase, time.Second, 500, 4)
		require.Error(t, err)
		require.Nil(t, runner)
		assert.ErrorIs(t, err, gocronscheduler.ErrLoggerNil)
	})

	t.Run("use case is nil", func(t *testing.T) {
		t.Parallel()

		runner, err := gocronscheduler.NewRunner(newTestLogger(), nil, time.Second, 500, 4)
		require.Error(t, err)
		require.Nil(t, runner)
		assert.ErrorIs(t, err, gocronscheduler.ErrCheckLinkUpdatesUseCaseNil)
	})

	t.Run("interval is invalid", func(t *testing.T) {
		t.Parallel()

		runner, err := gocronscheduler.NewRunner(newTestLogger(), testUseCase, 0, 500, 4)
		require.Error(t, err)
		require.Nil(t, runner)
		assert.ErrorIs(t, err, gocronscheduler.ErrCheckLinksScheduleInterval)
	})

	t.Run("interval is too short", func(t *testing.T) {
		t.Parallel()

		runner, err := gocronscheduler.NewRunner(newTestLogger(), testUseCase, 500*time.Millisecond, 500, 4)
		require.Error(t, err)
		require.Nil(t, runner)
		assert.ErrorIs(t, err, gocronscheduler.ErrCheckLinksScheduleInterval)
	})

	t.Run("batch size is invalid", func(t *testing.T) {
		t.Parallel()

		runner, err := gocronscheduler.NewRunner(newTestLogger(), testUseCase, time.Second, 0, 4)
		require.Error(t, err)
		require.Nil(t, runner)
		assert.ErrorIs(t, err, gocronscheduler.ErrCheckLinksBatchSizeInvalid)
	})

	t.Run("workers is invalid", func(t *testing.T) {
		t.Parallel()

		runner, err := gocronscheduler.NewRunner(newTestLogger(), testUseCase, time.Second, 500, 0)
		require.Error(t, err)
		require.Nil(t, runner)
		assert.ErrorIs(t, err, gocronscheduler.ErrCheckLinksWorkersInvalid)
	})
}

func TestRunnerRun(t *testing.T) {
	t.Parallel()

	called := make(chan struct{}, 1)

	var receivedCommand command.CheckLinkUpdatesCommand

	testUseCase := checkLinkUpdatesUseCaseFunc(
		func(_ context.Context, cmd command.CheckLinkUpdatesCommand) (command.CheckLinkUpdatesResult, error) {
			receivedCommand = cmd

			select {
			case called <- struct{}{}:
			default:
			}

			return command.CheckLinkUpdatesResult{
				CheckedLinks: 1,
				SentUpdates:  0,
			}, nil
		},
	)

	runner, err := gocronscheduler.NewRunner(newTestLogger(), testUseCase, time.Hour, 500, 6)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	runErrCh := make(chan error, 1)

	go func() {
		runErrCh <- runner.Run(ctx)
	}()

	select {
	case <-called:
	case <-time.After(2 * time.Second):
		t.Fatal("expected use case to be called by scheduler")
	}

	cancel()

	select {
	case runErr := <-runErrCh:
		require.ErrorIs(t, runErr, context.Canceled)
	case <-time.After(2 * time.Second):
		t.Fatal("runner did not stop on context cancellation")
	}

	assert.Equal(t, uint64(500), receivedCommand.BatchSize)
	assert.Equal(t, 6, receivedCommand.Workers)
}

func newTestLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}
