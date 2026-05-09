package botgrpc_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts"
	botgrpc "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/scrapper/out/bot/grpc"
)

func TestSenderSendLinkUpdateValidationError(t *testing.T) {
	t.Parallel()

	sender := &botgrpc.Sender{}

	err := sender.SendLinkUpdate(context.Background(), ports.LinkUpdate{
		ID:      10,
		LinkURL: "",
		Message: "updated",
		ChatIDs: []domain.ChatID{1},
	})
	require.Error(t, err)
	require.ErrorIs(t, err, contracts.ErrLinkUpdateURLRequired)
	assert.Contains(t, err.Error(), "validate link update event")
}
