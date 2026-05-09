package grpcin

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	scrapperv1 "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/gen/go/grpc/scrapper/v1"
	appscrapper "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/command"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/query"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/transporterrors"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/slicesx"
)

type RegisterChatUseCase interface {
	Handle(ctx context.Context, cmd command.RegisterChatCommand) error
}

type UnregisterChatUseCase interface {
	Handle(ctx context.Context, cmd command.UnregisterChatCommand) error
}

type AddLinkUseCase interface {
	Handle(ctx context.Context, cmd command.AddLinkCommand) (command.AddLinkResult, error)
}

type RemoveLinkUseCase interface {
	Handle(ctx context.Context, cmd command.RemoveLinkCommand) (command.RemoveLinkResult, error)
}

type ListLinksQuery interface {
	Handle(ctx context.Context, q query.ListLinksQuery) (query.ListLinksResult, error)
}

type Server struct {
	scrapperv1.UnimplementedScrapperServiceServer
	logger         *slog.Logger
	registerChat   RegisterChatUseCase
	unregisterChat UnregisterChatUseCase
	addLink        AddLinkUseCase
	removeLink     RemoveLinkUseCase
	listLinks      ListLinksQuery
}

func NewServer(
	logger *slog.Logger,
	registerChat RegisterChatUseCase,
	unregisterChat UnregisterChatUseCase,
	addLink AddLinkUseCase,
	removeLink RemoveLinkUseCase,
	listLinks ListLinksQuery,
) (*Server, error) {
	switch {
	case logger == nil:
		return nil, errors.New("logger is nil")
	case registerChat == nil:
		return nil, errors.New("register chat use case is nil")
	case unregisterChat == nil:
		return nil, errors.New("unregister chat use case is nil")
	case addLink == nil:
		return nil, errors.New("add link use case is nil")
	case removeLink == nil:
		return nil, errors.New("remove link use case is nil")
	case listLinks == nil:
		return nil, errors.New("list links query is nil")
	default:
		return &Server{
			logger:         logger,
			registerChat:   registerChat,
			unregisterChat: unregisterChat,
			addLink:        addLink,
			removeLink:     removeLink,
			listLinks:      listLinks,
		}, nil
	}
}

func (s *Server) Register(registrar grpc.ServiceRegistrar) error {
	if registrar == nil {
		return errors.New("grpc registrar is nil")
	}

	scrapperv1.RegisterScrapperServiceServer(registrar, s)

	return nil
}

func (s *Server) RegisterChat(ctx context.Context, req *scrapperv1.RegisterChatRequest) (*emptypb.Empty, error) {
	if req == nil {
		return nil, newStatusError(codes.InvalidArgument, transporterrors.CodeBadRequest, "request is required")
	}

	err := s.registerChat.Handle(ctx, command.RegisterChatCommand{
		ChatID: domain.ChatID(req.GetChatId()),
	})
	if err != nil {
		return nil, mapUseCaseError(err)
	}

	return &emptypb.Empty{}, nil
}

func (s *Server) DeleteChat(ctx context.Context, req *scrapperv1.DeleteChatRequest) (*emptypb.Empty, error) {
	if req == nil {
		return nil, newStatusError(codes.InvalidArgument, transporterrors.CodeBadRequest, "request is required")
	}

	err := s.unregisterChat.Handle(ctx, command.UnregisterChatCommand{
		ChatID: domain.ChatID(req.GetChatId()),
	})
	if err != nil {
		return nil, mapUseCaseError(err)
	}

	return &emptypb.Empty{}, nil
}

func (s *Server) ListLinks(ctx context.Context, req *scrapperv1.ListLinksRequest) (*scrapperv1.ListLinksResponse, error) {
	if req == nil {
		return nil, newStatusError(codes.InvalidArgument, transporterrors.CodeBadRequest, "request is required")
	}

	result, err := s.listLinks.Handle(ctx, query.ListLinksQuery{
		ChatID: domain.ChatID(req.GetChatId()),
	})
	if err != nil {
		return nil, mapUseCaseError(err)
	}

	links := make([]*scrapperv1.LinkResponse, 0, len(result.Links))
	for _, link := range result.Links {
		links = append(links, &scrapperv1.LinkResponse{
			Id:   link.ID,
			Url:  link.URL,
			Tags: slicesx.CloneStrings(link.Tags),
		})
	}

	return &scrapperv1.ListLinksResponse{
		Links: links,
		Size:  result.Size,
	}, nil
}

func (s *Server) AddLink(ctx context.Context, req *scrapperv1.AddLinkRequest) (*scrapperv1.LinkResponse, error) {
	if req == nil {
		return nil, newStatusError(codes.InvalidArgument, transporterrors.CodeBadRequest, "request is required")
	}

	link := strings.TrimSpace(req.GetLink())
	if link == "" {
		return nil, newStatusError(codes.InvalidArgument, transporterrors.CodeBadRequest, "link is required")
	}

	result, err := s.addLink.Handle(ctx, command.AddLinkCommand{
		ChatID: domain.ChatID(req.GetChatId()),
		URL:    link,
		Tags:   slicesx.CloneStrings(req.GetTags()),
	})
	if err != nil {
		s.logger.Error(
			"add link failed",
			slog.Int64("chat_id", req.GetChatId()),
			slog.String("link", link),
			slog.Any("error", err),
		)

		return nil, mapUseCaseError(err)
	}

	return &scrapperv1.LinkResponse{
		Id:   result.ID,
		Url:  result.URL,
		Tags: slicesx.CloneStrings(result.Tags),
	}, nil
}

func (s *Server) RemoveLink(ctx context.Context, req *scrapperv1.RemoveLinkRequest) (*scrapperv1.LinkResponse, error) {
	if req == nil {
		return nil, newStatusError(codes.InvalidArgument, transporterrors.CodeBadRequest, "request is required")
	}

	link := strings.TrimSpace(req.GetLink())
	if link == "" {
		return nil, newStatusError(codes.InvalidArgument, transporterrors.CodeBadRequest, "link is required")
	}

	result, err := s.removeLink.Handle(ctx, command.RemoveLinkCommand{
		ChatID: domain.ChatID(req.GetChatId()),
		URL:    link,
	})
	if err != nil {
		return nil, mapUseCaseError(err)
	}

	return &scrapperv1.LinkResponse{
		Id:   result.ID,
		Url:  result.URL,
		Tags: slicesx.CloneStrings(result.Tags),
	}, nil
}

func mapUseCaseError(err error) error {
	switch {
	case errors.Is(err, appscrapper.ErrChatAlreadyExists):
		return newStatusError(codes.AlreadyExists, transporterrors.ScrapperCodeChatAlreadyExists, err.Error())
	case errors.Is(err, appscrapper.ErrLinkAlreadyExists):
		return newStatusError(codes.AlreadyExists, transporterrors.ScrapperCodeLinkAlreadyTracked, err.Error())
	case errors.Is(err, appscrapper.ErrChatNotFound):
		return newStatusError(codes.NotFound, transporterrors.ScrapperCodeChatNotFound, err.Error())
	case errors.Is(err, appscrapper.ErrLinkNotFound):
		return newStatusError(codes.NotFound, transporterrors.ScrapperCodeLinkNotFound, err.Error())
	case errors.Is(err, appscrapper.ErrLinkUnsupportedSource):
		return newStatusError(codes.InvalidArgument, transporterrors.ScrapperCodeLinkUnsupported, err.Error())
	default:
		return newStatusError(codes.Internal, transporterrors.CodeInternal, err.Error())
	}
}

func newStatusError(grpcCode codes.Code, apiCode, description string) error {
	st := status.New(grpcCode, description)

	withDetails, err := st.WithDetails(&scrapperv1.ApiErrorResponse{
		Code:        apiCode,
		Description: description,
	})
	if err != nil {
		return st.Err()
	}

	return withDetails.Err()
}
