package httpin

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/command"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/query"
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

type AddLinkTagUseCase interface {
	Handle(ctx context.Context, cmd command.AddLinkTagCommand) error
}

type RemoveLinkTagUseCase interface {
	Handle(ctx context.Context, cmd command.RemoveLinkTagCommand) error
}

type ListLinkTagsQuery interface {
	Handle(ctx context.Context, query query.ListLinkTagsQuery) (query.ListLinkTagsResult, error)
}

type Server struct {
	logger         *slog.Logger
	registerChat   RegisterChatUseCase
	unregisterChat UnregisterChatUseCase
	addLink        AddLinkUseCase
	removeLink     RemoveLinkUseCase
	listLinks      ListLinksQuery
	addLinkTag     AddLinkTagUseCase
	removeLinkTag  RemoveLinkTagUseCase
	listLinkTags   ListLinkTagsQuery
	responseCache  ResponseCache
}

func NewHandler(
	logger *slog.Logger,
	registerChat RegisterChatUseCase,
	unregisterChat UnregisterChatUseCase,
	addLink AddLinkUseCase,
	removeLink RemoveLinkUseCase,
	listLinks ListLinksQuery,
	addLinkTag AddLinkTagUseCase,
	removeLinkTag RemoveLinkTagUseCase,
	listLinkTags ListLinkTagsQuery,
	responseCache ...ResponseCache,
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
	case addLinkTag == nil:
		return nil, errors.New("add link tag use case is nil")
	case removeLinkTag == nil:
		return nil, errors.New("remove link tag use case is nil")
	case listLinkTags == nil:
		return nil, errors.New("list link tags query is nil")
	default:
		var cache ResponseCache
		if len(responseCache) > 0 {
			cache = responseCache[0]
		}

		return &Server{
			logger:         logger,
			registerChat:   registerChat,
			unregisterChat: unregisterChat,
			addLink:        addLink,
			removeLink:     removeLink,
			listLinks:      listLinks,
			addLinkTag:     addLinkTag,
			removeLinkTag:  removeLinkTag,
			listLinkTags:   listLinkTags,
			responseCache:  cache,
		}, nil
	}
}

func (h *Server) Register(mux *http.ServeMux) error {
	if mux == nil {
		return errors.New("serve mux is nil")
	}

	HandlerWithOptions(h, StdHTTPServerOptions{
		BaseRouter:       mux,
		Middlewares:      h.middlewares(),
		ErrorHandlerFunc: h.handleRouterError,
	})

	return nil
}
