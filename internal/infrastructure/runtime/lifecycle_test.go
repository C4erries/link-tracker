package appruntime_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appruntime "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/runtime"
)

func TestComposeRunFuncsNoRunsWaitsForContext(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := appruntime.ComposeRunFuncs()(ctx)

	require.ErrorIs(t, err, context.Canceled)
}

func TestComposeRunFuncsSingleRun(t *testing.T) {
	t.Parallel()

	called := false
	run := appruntime.ComposeRunFuncs(func(_ context.Context) error {
		called = true
		return nil
	})

	err := run(context.Background())

	require.NoError(t, err)
	assert.True(t, called)
}

func TestComposeRunFuncsCancelsSiblingWhenOneStops(t *testing.T) {
	t.Parallel()

	blockerStarted := make(chan struct{})

	blocker := func(ctx context.Context) error {
		close(blockerStarted)
		<-ctx.Done()

		return ctx.Err()
	}

	stopper := func(_ context.Context) error {
		<-blockerStarted
		return nil
	}

	err := appruntime.ComposeRunFuncs(blocker, stopper)(context.Background())

	require.NoError(t, err)
}

func TestComposeRunFuncsReturnsRealError(t *testing.T) {
	t.Parallel()

	wantErr := errors.New("boom")
	blockerStarted := make(chan struct{})

	blocker := func(ctx context.Context) error {
		close(blockerStarted)
		<-ctx.Done()

		return ctx.Err()
	}

	failing := func(_ context.Context) error {
		<-blockerStarted
		return wantErr
	}

	err := appruntime.ComposeRunFuncs(blocker, failing)(context.Background())

	require.ErrorIs(t, err, wantErr)
}

func TestJoinClosersRunsInReverseOrderAndJoinsErrors(t *testing.T) {
	t.Parallel()

	firstErr := errors.New("first")
	secondErr := errors.New("second")
	order := make([]string, 0, 2)

	closeFn := appruntime.JoinClosers(
		func() error {
			order = append(order, "first")
			return firstErr
		},
		func() error {
			order = append(order, "second")
			return secondErr
		},
	)

	err := closeFn()

	assert.Equal(t, []string{"second", "first"}, order)
	require.ErrorIs(t, err, firstErr)
	require.ErrorIs(t, err, secondErr)
}
