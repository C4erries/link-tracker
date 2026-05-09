package grpcin

import (
	"context"
	"errors"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	botv1 "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/gen/go/grpc/bot/v1"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/command"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/contracts"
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

	updateEvent := contracts.LinkUpdateEvent{
		LinkID:    req.GetLinkId(),
		LinkURL:   req.GetLinkUrl(),
		Message:   req.GetMessage(),
		TgChatIDs: req.GetTgChatIds(),
	}

	updateEvent.Normalize()

	if err := updateEvent.Validate(); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	err := s.useCase.Handle(ctx, contracts.EventToNotifyLinkUpdateCommand(updateEvent))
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
