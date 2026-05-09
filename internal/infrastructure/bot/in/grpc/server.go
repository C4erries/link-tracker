package grpcin

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	botv1 "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/gen/go/grpc/bot/v1"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/command"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
)

type NotifyLinkUpdateUseCase interface {
	Handle(ctx context.Context, cmd command.NotifyLinkUpdateCommand) error
}

type Server struct {
	botv1.UnimplementedBotUpdatesServiceServer
	useCase NotifyLinkUpdateUseCase
}

func NewServer(useCase NotifyLinkUpdateUseCase) (*Server, error) {
	if useCase == nil {
		return nil, errors.New("notify link update use case is nil")
	}

	return &Server{useCase: useCase}, nil
}

func (s *Server) Register(registrar grpc.ServiceRegistrar) error {
	if registrar == nil {
		return errors.New("grpc registrar is nil")
	}

	botv1.RegisterBotUpdatesServiceServer(registrar, s)

	return nil
}

func (s *Server) SendLinkUpdate(ctx context.Context, req *botv1.SendLinkUpdateRequest) (*emptypb.Empty, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	rawURL := strings.TrimSpace(req.GetLinkUrl())
	if rawURL == "" {
		return nil, status.Error(codes.InvalidArgument, "link_url is required")
	}

	if _, err := url.ParseRequestURI(rawURL); err != nil {
		return nil, status.Error(codes.InvalidArgument, fmt.Sprintf("link_url is invalid: %v", err))
	}

	message := strings.TrimSpace(req.GetMessage())
	if message == "" {
		return nil, status.Error(codes.InvalidArgument, "message is required")
	}

	if len(req.GetTgChatIds()) == 0 {
		return nil, status.Error(codes.InvalidArgument, "tg_chat_ids is required")
	}

	err := s.useCase.Handle(ctx, command.NotifyLinkUpdateCommand{
		Message: message,
		ChatIDs: toDomainChatIDs(req.GetTgChatIds()),
	})
	if err != nil {
		switch {
		case errors.Is(err, command.ErrLinkUpdateMessageRequired), errors.Is(err, command.ErrLinkUpdateChatIDsRequired):
			return nil, status.Error(codes.InvalidArgument, err.Error())
		default:
			return nil, status.Error(codes.Internal, err.Error())
		}
	}

	return &emptypb.Empty{}, nil
}

func toDomainChatIDs(chatIDs []int64) []domain.ChatID {
	out := make([]domain.ChatID, 0, len(chatIDs))
	for _, chatID := range chatIDs {
		out = append(out, domain.ChatID(chatID))
	}

	return out
}
