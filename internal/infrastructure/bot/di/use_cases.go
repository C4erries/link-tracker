package di

import (
	"fmt"

	app "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/command"
	botports "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/query"
	telegramclient "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/clients/telegram"
	botmetrics "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/metrics"
	telegramout "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/out/telegram"
)

type botUseCases struct {
	startTrack           *command.StartTrackHandler
	ensureChatRegistered *command.EnsureChatRegisteredHandler
	cancelTrack          *command.CancelTrackHandler
	untrack              *command.UntrackHandler
	provideTrackURL      *command.ProvideTrackURLHandler
	processTrackInput    *command.ProcessTrackInputHandler
	registerChat         *command.RegisterChatHandler
	listTrackedLinks     *query.ListTrackedLinksHandler
}

func newBotUseCases(
	trackRepository botports.TrackRepository,
	transactor app.Transactor,
	scrapperGateway botports.ScrapperGateway,
	trackedLinksQueryGateway query.TrackedLinksQueryGateway,
) (botUseCases, error) {
	startTrack, err := command.NewStartTrackHandler(trackRepository, transactor)
	if err != nil {
		return botUseCases{}, fmt.Errorf("create start track use case: %w", err)
	}

	ensureChatRegistered, err := command.NewEnsureChatRegisteredHandler(scrapperGateway)
	if err != nil {
		return botUseCases{}, fmt.Errorf("create ensure chat registered use case: %w", err)
	}

	cancelTrack, err := command.NewCancelTrackHandler(transactor, trackRepository)
	if err != nil {
		return botUseCases{}, fmt.Errorf("create cancel track use case: %w", err)
	}

	untrack, err := command.NewUntrackHandler(scrapperGateway)
	if err != nil {
		return botUseCases{}, fmt.Errorf("create untrack use case: %w", err)
	}

	provideTrackURL, err := command.NewProvideTrackURLHandler(trackRepository, transactor)
	if err != nil {
		return botUseCases{}, fmt.Errorf("create provide track url use case: %w", err)
	}

	provideTrackTags, err := command.NewProvideTrackTagsHandler(transactor, trackRepository, scrapperGateway)
	if err != nil {
		return botUseCases{}, fmt.Errorf("create provide track tags use case: %w", err)
	}

	processTrackInput, err := command.NewProcessTrackInputHandler(
		trackRepository,
		provideTrackURL,
		provideTrackTags,
	)
	if err != nil {
		return botUseCases{}, fmt.Errorf("create process track input use case: %w", err)
	}

	registerChat, err := command.NewRegisterChatHandler(scrapperGateway)
	if err != nil {
		return botUseCases{}, fmt.Errorf("create register chat use case: %w", err)
	}

	listTrackedLinks, err := query.NewListTrackedLinksHandler(trackedLinksQueryGateway)
	if err != nil {
		return botUseCases{}, fmt.Errorf("create list tracked links query: %w", err)
	}

	return botUseCases{
		startTrack:           startTrack,
		ensureChatRegistered: ensureChatRegistered,
		cancelTrack:          cancelTrack,
		untrack:              untrack,
		provideTrackURL:      provideTrackURL,
		processTrackInput:    processTrackInput,
		registerChat:         registerChat,
		listTrackedLinks:     listTrackedLinks,
	}, nil
}

func newNotifyLinkUpdateUseCase(client *telegramclient.Client, m *botmetrics.Metrics) (*command.NotifyLinkUpdateHandler, error) {
	notifier, err := telegramout.NewNotifier(client)
	if err != nil {
		return nil, fmt.Errorf("create telegram notifier: %w", err)
	}

	var sender botports.NotificationSender = notifier
	if m != nil {
		sender = telegramout.NewNotifierDecorator(notifier, m)
	}

	useCase, err := command.NewNotifyLinkUpdateHandler(sender)
	if err != nil {
		return nil, fmt.Errorf("create notify link update use case: %w", err)
	}

	return useCase, nil
}
