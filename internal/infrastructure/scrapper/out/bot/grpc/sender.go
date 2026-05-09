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
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

const defaultCallTimeout = 5 * time.Second

var (
	ErrTargetRequired            = errors.New("bot grpc target is required")
	ErrUnexpectedGRPCError       = errors.New("unexpected grpc error")
	ErrLinkUpdateURLRequired     = errors.New("link update url is required")
	ErrLinkUpdateMessageRequired = errors.New("link update message is required")
	ErrChatIDsRequired           = errors.New("link update chat ids are required")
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
	urlValue := strings.TrimSpace(update.LinkURL)
	if urlValue == "" {
		return ErrLinkUpdateURLRequired
	}

	message := strings.TrimSpace(update.Message)
	if message == "" {
		return ErrLinkUpdateMessageRequired
	}

	if len(update.ChatIDs) == 0 {
		return ErrChatIDsRequired
	}

	callCtx, cancel := withTimeout(ctx, s.timeout)
	defer cancel()

	_, err := s.client.SendLinkUpdate(callCtx, &botv1.SendLinkUpdateRequest{
		LinkId:    update.ID,
		LinkUrl:   urlValue,
		Message:   message,
		TgChatIds: mapChatIDs(update.ChatIDs),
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

func mapChatIDs(chatIDs []domain.ChatID) []int64 {
	if len(chatIDs) == 0 {
		return nil
	}

	mapped := make([]int64, 0, len(chatIDs))
	for _, chatID := range chatIDs {
		mapped = append(mapped, int64(chatID))
	}

	return mapped
}
