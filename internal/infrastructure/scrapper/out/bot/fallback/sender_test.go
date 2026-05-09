package fallback_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports/mocks"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/bot/fallback"
)

func newDiscardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func sampleUpdate() ports.LinkUpdate {
	return ports.LinkUpdate{LinkURL: "https://example.com"}
}

func TestSender_PrimarySuccess_NoFallback(t *testing.T) {
	primary := mocks.NewLinkUpdateSender(t)
	fb := mocks.NewLinkUpdateSender(t)

	primary.EXPECT().SendLinkUpdate(t.Context(), sampleUpdate()).Return(nil).Once()

	sender, err := fallback.NewSender(primary, fb, func(error) bool { return true }, newDiscardLogger())
	require.NoError(t, err)

	require.NoError(t, sender.SendLinkUpdate(t.Context(), sampleUpdate()))
}

// TC-5.1 Падение основного транспорта
func TestSender_PrimaryTransportError_FallbackSuccess(t *testing.T) {
	primary := mocks.NewLinkUpdateSender(t)
	fb := mocks.NewLinkUpdateSender(t)

	transientErr := errors.New("network down")
	primary.EXPECT().SendLinkUpdate(t.Context(), sampleUpdate()).Return(transientErr).Once()
	fb.EXPECT().SendLinkUpdate(t.Context(), sampleUpdate()).Return(nil).Once()

	classify := func(err error) bool { return errors.Is(err, transientErr) }
	sender, err := fallback.NewSender(primary, fb, classify, newDiscardLogger())
	require.NoError(t, err)

	require.NoError(t, sender.SendLinkUpdate(t.Context(), sampleUpdate()))
}

func TestSender_NonTransportError_NoFallback(t *testing.T) {
	primary := mocks.NewLinkUpdateSender(t)
	fb := mocks.NewLinkUpdateSender(t)

	validationErr := errors.New("bad request")
	primary.EXPECT().SendLinkUpdate(t.Context(), sampleUpdate()).Return(validationErr).Once()

	sender, err := fallback.NewSender(primary, fb, func(error) bool { return false }, newDiscardLogger())
	require.NoError(t, err)

	err = sender.SendLinkUpdate(t.Context(), sampleUpdate())
	require.ErrorIs(t, err, validationErr)
}

func TestSender_BothFail_ReturnsJoinedError(t *testing.T) {
	primary := mocks.NewLinkUpdateSender(t)
	fb := mocks.NewLinkUpdateSender(t)

	primaryErr := errors.New("primary down")
	fallbackErr := errors.New("kafka down")
	primary.EXPECT().SendLinkUpdate(t.Context(), sampleUpdate()).Return(primaryErr).Once()
	fb.EXPECT().SendLinkUpdate(t.Context(), sampleUpdate()).Return(fallbackErr).Once()

	sender, err := fallback.NewSender(primary, fb, func(error) bool { return true }, newDiscardLogger())
	require.NoError(t, err)

	err = sender.SendLinkUpdate(t.Context(), sampleUpdate())
	require.ErrorIs(t, err, primaryErr)
	require.ErrorIs(t, err, fallbackErr)
}

func TestSender_ContextCanceled_NoFallback(t *testing.T) {
	primary := mocks.NewLinkUpdateSender(t)
	fb := mocks.NewLinkUpdateSender(t)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	primary.EXPECT().SendLinkUpdate(ctx, sampleUpdate()).Return(context.Canceled).Once()

	sender, err := fallback.NewSender(primary, fb, func(error) bool { return true }, newDiscardLogger())
	require.NoError(t, err)

	err = sender.SendLinkUpdate(ctx, sampleUpdate())
	require.ErrorIs(t, err, context.Canceled)
}

func TestNewSender_Validation(t *testing.T) {
	primary := mocks.NewLinkUpdateSender(t)
	fb := mocks.NewLinkUpdateSender(t)
	classify := func(error) bool { return true }

	_, err := fallback.NewSender(nil, fb, classify, nil)
	require.ErrorIs(t, err, fallback.ErrPrimaryNil)

	_, err = fallback.NewSender(primary, nil, classify, nil)
	require.ErrorIs(t, err, fallback.ErrFallbackNil)

	_, err = fallback.NewSender(primary, fb, nil, nil)
	require.ErrorIs(t, err, fallback.ErrClassifierNil)
}
