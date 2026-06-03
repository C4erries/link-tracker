package di

import (
	"fmt"

	app "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/command"
	appports "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/scrapper/query"
)

type scrapperMetadataFetcher interface {
	appports.LinkMetadataFetcher
	appports.LinkChangeObserver
}

type scrapperUseCases struct {
	registerChat   *command.RegisterChatHandler
	unregisterChat *command.UnregisterChatHandler
	addLink        *command.AddLinkHandler
	removeLink     *command.RemoveLinkHandler
	listLinks      *query.ListLinksHandler
	addLinkTag     *command.AddLinkTagHandler
	removeLinkTag  *command.RemoveLinkTagHandler
	listLinkTags   *query.ListLinkTagsHandler
}

func newScrapperUseCases(repository scrapperRepository, metadataFetcher appports.LinkMetadataFetcher) (scrapperUseCases, error) {
	registerChat, err := command.NewRegisterChatHandler(repository)
	if err != nil {
		return scrapperUseCases{}, fmt.Errorf("create register chat use case: %w", err)
	}

	unregisterChat, err := command.NewUnregisterChatHandler(repository)
	if err != nil {
		return scrapperUseCases{}, fmt.Errorf("create unregister chat use case: %w", err)
	}

	addLink, err := command.NewAddLinkHandler(repository, metadataFetcher)
	if err != nil {
		return scrapperUseCases{}, fmt.Errorf("create add link use case: %w", err)
	}

	removeLink, err := command.NewRemoveLinkHandler(repository)
	if err != nil {
		return scrapperUseCases{}, fmt.Errorf("create remove link use case: %w", err)
	}

	listLinks, err := query.NewListLinksHandler(repository)
	if err != nil {
		return scrapperUseCases{}, fmt.Errorf("create list links query: %w", err)
	}

	addLinkTag, err := command.NewAddLinkTagHandler(repository)
	if err != nil {
		return scrapperUseCases{}, fmt.Errorf("create add link tag use case: %w", err)
	}

	removeLinkTag, err := command.NewRemoveLinkTagHandler(repository)
	if err != nil {
		return scrapperUseCases{}, fmt.Errorf("create remove link tag use case: %w", err)
	}

	listLinkTags, err := query.NewListLinkTagsHandler(repository)
	if err != nil {
		return scrapperUseCases{}, fmt.Errorf("create list link tags query: %w", err)
	}

	return scrapperUseCases{
		registerChat:   registerChat,
		unregisterChat: unregisterChat,
		addLink:        addLink,
		removeLink:     removeLink,
		listLinks:      listLinks,
		addLinkTag:     addLinkTag,
		removeLinkTag:  removeLinkTag,
		listLinkTags:   listLinkTags,
	}, nil
}

func newCheckLinkUpdatesUseCase(
	repository scrapperRepository,
	transactor app.Transactor,
	metadataFetcher scrapperMetadataFetcher,
	updateSender appports.LinkUpdateSender,
) (*command.CheckLinkUpdatesHandler, error) {
	useCase, err := command.NewCheckLinkUpdatesHandler(repository, metadataFetcher, updateSender, transactor)
	if err != nil {
		return nil, fmt.Errorf("create check link updates use case: %w", err)
	}

	return useCase, nil
}
