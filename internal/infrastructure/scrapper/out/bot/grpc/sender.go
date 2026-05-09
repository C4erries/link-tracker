package botgrpc

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	botv1 "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/gen/go/grpc/bot/v1"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts"
)

const defaultCallTimeout = 5 * time.Second

var (
	ErrTargetRequired      = errors.New("bot grpc target is required")
	ErrUnexpectedGRPCError = errors.New("unexpected grpc error")
)

type Sender struct {
	conn    *grpc.ClientConn
	client  botv1.BotUpdatesServiceClient
	timeout time.Duration
}

func NewSender(target string, timeout time.Duration) (*Sender, error) {
	normalizedTarget := strings.TrimSpace(target)
	if normalizedTarget == "" {
		return nil, ErrTargetRequired
	}

	if timeout <= 0 {
		timeout = defaultCallTimeout
	}

	conn, err := grpc.NewClient(
		normalizedTarget,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return nil, fmt.Errorf("create bot grpc client: %w", err)
	}

	return &Sender{
		conn:    conn,
		client:  botv1.NewBotUpdatesServiceClient(conn),
		timeout: timeout,
	}, nil
}

func (s *Sender) Close() error {
	if s == nil || s.conn == nil {
		return nil
	}

	if err := s.conn.Close(); err != nil {
		return fmt.Errorf("close bot grpc conn: %w", err)
	}

	return nil
}

func (s *Sender) SendLinkUpdate(ctx context.Context, update ports.LinkUpdate) error {
	updateEvent := contracts.LinkUpdateToEvent(update)
	updateEvent.Normalize()

	if err := updateEvent.Validate(); err != nil {
		return fmt.Errorf("validate link update event: %w", err)
	}

	callCtx, cancel := withTimeout(ctx, s.timeout)
	defer cancel()

	_, err := s.client.SendLinkUpdate(callCtx, &botv1.SendLinkUpdateRequest{
		LinkId:    updateEvent.LinkID,
		LinkUrl:   updateEvent.LinkURL,
		Message:   updateEvent.Message,
		TgChatIds: updateEvent.TgChatIDs,
	})
	if err != nil {
		return wrapGRPCError("send link update", err)
	}

	return nil
}

func withTimeout(ctx context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}

	return context.WithTimeout(ctx, timeout)
}

func wrapGRPCError(op string, err error) error {
	st, ok := status.FromError(err)
	if !ok {
		return fmt.Errorf("%w: op=%s err=%w", ErrUnexpectedGRPCError, op, err)
	}

	return fmt.Errorf("%w: op=%s code=%s description=%s", ErrUnexpectedGRPCError, op, st.Code(), strings.TrimSpace(st.Message()))
}
