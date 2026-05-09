package di

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	nethttp "net/http"
	"strings"
	"sync"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"google.golang.org/grpc"

	app "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/command"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/bot/query"
	telegramclient "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/clients/telegram"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/config"
	grpcin "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/grpc"
	httpin "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/http"
	telegram "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/in/telegram/handlers"
	memoryout "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/out/memory"
	scrappergrpc "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/out/scrapper/grpc"
	scrapperhttp "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/out/scrapper/http"
	telegramout "gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/out/telegram"
)

const (
	startCommandDescription   = "запустить бота"
	helpCommandDescription    = "показать список команд"
	trackCommandDescription   = "начать отслеживание ссылки"
	untrackCommandDescription = "прекратить отслеживание " +
		"ссылки"
	listCommandDescription   = "показать отслеживаемые ссылки"
	cancelCommandDescription = "отменить текущий процесс " +
		"отслеживания"

	httpReadHeaderTimeout = 5 * time.Second
)

type BotContainer struct {
	Runner                 *telegram.Runner
	HTTPServer             *nethttp.Server
	GRPCServer             *grpc.Server
	GRPCAddr               string
	scrapperReadinessCheck ScrapperReadinessChecker
	closeFn                func() error
}

type ScrapperReadinessChecker interface {
	Check(ctx context.Context) error
}

func NewBotContainer(baseLogger *slog.Logger) (*BotContainer, error) {
	if baseLogger == nil {
		return nil, errors.New("base logger is nil")
	}

	cfg, err := config.Load()
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}

	storage := memoryout.NewInMemoryStorage(cfg.Storage.Session.TTL, cfg.Storage.Session.MaxSize)
	transactor := memoryout.NewNoopTransactor()
	trackRepository := memoryout.NewTrackRepository(storage)

	scrapperDeps, err := newScrapperDependencies(&cfg)
	if err != nil {
		return nil, err
	}

	useCases, err := newBotUseCases(trackRepository, transactor, scrapperDeps.gateway, scrapperDeps.trackedLinksQueryGateway)
	if err != nil {
		return nil, err
	}

	registry, err := newCommandRegistry(useCases)
	if err != nil {
		return nil, err
	}

	dispatcher, err := telegram.NewDispatcher(baseLogger.With(slog.String("component", "dispatcher")), registry)
	if err != nil {
		return nil, fmt.Errorf("create dispatcher: %w", err)
	}

	client, err := newTelegramClient(&cfg, baseLogger.With(slog.String("component", "telegram_client")))
	if err != nil {
		return nil, err
	}

	notifyLinkUpdateUseCase, err := newNotifyLinkUpdateUseCase(client)
	if err != nil {
		return nil, err
	}

	incomingTransport, err := newIncomingTransport(&cfg, baseLogger, notifyLinkUpdateUseCase)
	if err != nil {
		return nil, err
	}

	if err = setTelegramCommands(client, registry); err != nil {
		return nil, err
	}

	runner, err := telegram.NewRunner(baseLogger.With(slog.String("component", "telegram_runner")), client, dispatcher)
	if err != nil {
		return nil, fmt.Errorf("create runner: %w", err)
	}

	return &BotContainer{
		Runner:                 runner,
		HTTPServer:             incomingTransport.httpServer,
		GRPCServer:             incomingTransport.grpcServer,
		GRPCAddr:               incomingTransport.grpcAddr,
		scrapperReadinessCheck: scrapperDeps.readinessChecker,
		closeFn:                scrapperDeps.closeFn,
	}, nil
}

func (c *BotContainer) Close() error {
	if c == nil || c.closeFn == nil {
		return nil
	}

	return c.closeFn()
}

func (c *BotContainer) WaitScrapperReady(ctx context.Context, logger *slog.Logger) error {
	if c == nil {
		return errors.New("bot container is nil")
	}

	if c.scrapperReadinessCheck == nil {
		return errors.New("scrapper readiness checker is nil")
	}

	if logger == nil {
		return errors.New("logger is nil")
	}

	const (
		checkInterval = time.Second
		checkTimeout  = 2 * time.Second
	)

	for {
		checkCtx, cancel := context.WithTimeout(ctx, checkTimeout)
		err := c.scrapperReadinessCheck.Check(checkCtx)

		cancel()

		if err == nil {
			logger.Info("scrapper dependency is ready")
			return nil
		}

		logger.Warn(
			"scrapper dependency is unavailable, retrying",
			slog.String("error", err.Error()),
		)

		select {
		case <-ctx.Done():
			return fmt.Errorf("wait scrapper ready: %w", ctx.Err())
		case <-time.After(checkInterval):
		}
	}
}

type scrapperDependencies struct {
	gateway                  ports.ScrapperGateway
	trackedLinksQueryGateway query.TrackedLinksQueryGateway
	readinessChecker         ScrapperReadinessChecker
	closeFn                  func() error
}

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

type incomingTransport struct {
	httpServer *nethttp.Server
	grpcServer *grpc.Server
	grpcAddr   string
}

func newScrapperDependencies(cfg *config.Config) (scrapperDependencies, error) {
	timeout := time.Duration(cfg.Scrapper.TimeoutSec) * time.Second

	switch cfg.Scrapper.Transport {
	case config.TransportHTTP:
		httpGateway, err := scrapperhttp.NewGateway(cfg.Scrapper.HTTP.BaseURL, timeout)
		if err != nil {
			return scrapperDependencies{}, fmt.Errorf("create scrapper http client: %w", err)
		}

		healthChecker, err := scrapperhttp.NewHealthChecker(cfg.Scrapper.HTTP.BaseURL, timeout)
		if err != nil {
			return scrapperDependencies{}, fmt.Errorf("create scrapper http health checker: %w", err)
		}

		return scrapperDependencies{
			gateway:                  httpGateway,
			trackedLinksQueryGateway: httpGateway,
			readinessChecker:         healthChecker,
		}, nil
	case config.TransportGRPC:
		grpcGateway, err := scrappergrpc.NewGateway(cfg.Scrapper.GRPC.Target, timeout)
		if err != nil {
			return scrapperDependencies{}, fmt.Errorf("create scrapper grpc client: %w", err)
		}

		return scrapperDependencies{
			gateway:                  grpcGateway,
			trackedLinksQueryGateway: grpcGateway,
			readinessChecker:         grpcGateway,
			closeFn: func() error {
				if closeErr := grpcGateway.Close(); closeErr != nil {
					return fmt.Errorf("close scrapper client: %w", closeErr)
				}

				return nil
			},
		}, nil
	default:
		return scrapperDependencies{}, fmt.Errorf("unsupported scrapper transport: %s", cfg.Scrapper.Transport)
	}
}

func newBotUseCases(
	trackRepository ports.TrackRepository,
	transactor app.Transactor,
	scrapperGateway ports.ScrapperGateway,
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

func newCommandRegistry(useCases botUseCases) (*telegram.CommandRegistry, error) {
	registry := telegram.NewCommandRegistry()

	startHandler, err := handlers.NewStartHandler(useCases.registerChat)
	if err != nil {
		return nil, fmt.Errorf("create start handler: %w", err)
	}

	trackHandler, err := handlers.NewTrackHandler(
		useCases.startTrack,
		useCases.ensureChatRegistered,
		useCases.provideTrackURL,
	)
	if err != nil {
		return nil, fmt.Errorf("create track handler: %w", err)
	}

	untrackHandler, err := handlers.NewUntrackHandler(useCases.untrack)
	if err != nil {
		return nil, fmt.Errorf("create untrack handler: %w", err)
	}

	listHandler, err := handlers.NewListHandler(useCases.listTrackedLinks)
	if err != nil {
		return nil, fmt.Errorf("create list handler: %w", err)
	}

	cancelHandler, err := handlers.NewCancelHandler(useCases.cancelTrack)
	if err != nil {
		return nil, fmt.Errorf("create cancel handler: %w", err)
	}

	helpHandler, err := handlers.NewHelpHandler(registry)
	if err != nil {
		return nil, fmt.Errorf("create help handler: %w", err)
	}

	unknownHandler, err := handlers.NewUnknownHandler(useCases.processTrackInput)
	if err != nil {
		return nil, fmt.Errorf("create unknown handler: %w", err)
	}

	if err = registerCommand(registry, telegram.CommandTypeStart, startCommandDescription, startHandler); err != nil {
		return nil, err
	}

	if err = registerCommand(registry, telegram.CommandTypeHelp, helpCommandDescription, helpHandler); err != nil {
		return nil, err
	}

	if err = registerCommand(registry, telegram.CommandTypeTrack, trackCommandDescription, trackHandler); err != nil {
		return nil, err
	}

	if err = registerCommand(registry, telegram.CommandTypeUntrack, untrackCommandDescription, untrackHandler); err != nil {
		return nil, err
	}

	if err = registerCommand(registry, telegram.CommandTypeList, listCommandDescription, listHandler); err != nil {
		return nil, err
	}

	if err = registerCommand(registry, telegram.CommandTypeCancel, cancelCommandDescription, cancelHandler); err != nil {
		return nil, err
	}

	if err = registry.SetUnknownHandler(unknownHandler); err != nil {
		return nil, fmt.Errorf("set unknown handler: %w", err)
	}

	return registry, nil
}

func registerCommand(
	registry *telegram.CommandRegistry,
	commandType telegram.CommandType,
	description string,
	handler telegram.Handler,
) error {
	if err := registry.Register(commandType, telegram.CommandSpec{Description: description}, handler); err != nil {
		return fmt.Errorf("register %s command: %w", commandType, err)
	}

	return nil
}

func newTelegramClient(cfg *config.Config, logger *slog.Logger) (*telegramclient.Client, error) {
	if cfg.Telegram.Enabled {
		client, err := telegramclient.NewClient(*cfg, logger)
		if err != nil {
			return nil, fmt.Errorf("create client: %w", err)
		}

		return client, nil
	}

	disabledCfg := *cfg
	if strings.TrimSpace(disabledCfg.Telegram.Token) == "" {
		disabledCfg.Telegram.Token = "disabled-token"
	}

	client, err := telegramclient.NewClientWithFactory(disabledCfg, logger, func(_ string) (telegramclient.BotAPI, error) {
		return newNoopTelegramAPI(), nil
	})
	if err != nil {
		return nil, fmt.Errorf("create noop telegram client: %w", err)
	}

	return client, nil
}

func newNotifyLinkUpdateUseCase(client *telegramclient.Client) (*command.NotifyLinkUpdateHandler, error) {
	notifier, err := telegramout.NewNotifier(client)
	if err != nil {
		return nil, fmt.Errorf("create telegram notifier: %w", err)
	}

	useCase, err := command.NewNotifyLinkUpdateHandler(notifier)
	if err != nil {
		return nil, fmt.Errorf("create notify link update use case: %w", err)
	}

	return useCase, nil
}

func newIncomingTransport(
	cfg *config.Config,
	baseLogger *slog.Logger,
	notifyLinkUpdateUseCase *command.NotifyLinkUpdateHandler,
) (incomingTransport, error) {
	switch cfg.Scrapper.Transport {
	case config.TransportHTTP:
		updatesHandler, err := httpin.NewUpdatesHandler(
			baseLogger.With(slog.String("component", "updates_http_handler")),
			notifyLinkUpdateUseCase,
		)
		if err != nil {
			return incomingTransport{}, fmt.Errorf("create updates http handler: %w", err)
		}

		mux := nethttp.NewServeMux()
		if err = updatesHandler.Register(mux); err != nil {
			return incomingTransport{}, fmt.Errorf("register updates http handler: %w", err)
		}

		if err = httpin.RegisterHealthRoute(mux); err != nil {
			return incomingTransport{}, fmt.Errorf("register health route: %w", err)
		}

		return incomingTransport{
			httpServer: &nethttp.Server{
				Addr:              cfg.HTTP.Addr,
				Handler:           mux,
				ReadHeaderTimeout: httpReadHeaderTimeout,
			},
		}, nil
	case config.TransportGRPC:
		updatesHandler, err := grpcin.NewServer(notifyLinkUpdateUseCase)
		if err != nil {
			return incomingTransport{}, fmt.Errorf("create updates grpc handler: %w", err)
		}

		grpcServer := grpc.NewServer()
		if err = updatesHandler.Register(grpcServer); err != nil {
			return incomingTransport{}, fmt.Errorf("register updates grpc handler: %w", err)
		}

		healthMux := nethttp.NewServeMux()
		if err = httpin.RegisterHealthRoute(healthMux); err != nil {
			return incomingTransport{}, fmt.Errorf("register health route: %w", err)
		}

		return incomingTransport{
			httpServer: &nethttp.Server{
				Addr:              cfg.HTTP.Addr,
				Handler:           healthMux,
				ReadHeaderTimeout: httpReadHeaderTimeout,
			},
			grpcServer: grpcServer,
			grpcAddr:   cfg.GRPC.Addr,
		}, nil
	default:
		return incomingTransport{}, fmt.Errorf("unsupported scrapper transport: %s", cfg.Scrapper.Transport)
	}
}

func setTelegramCommands(client *telegramclient.Client, registry *telegram.CommandRegistry) error {
	botCommands := make([]tgbotapi.BotCommand, 0, len(registry.ListCommands()))
	for _, registeredCommand := range registry.ListCommands() {
		botCommands = append(botCommands, tgbotapi.BotCommand{
			Command:     registeredCommand.Type.String(),
			Description: registeredCommand.Spec.Description,
		})
	}

	if err := client.SetMyCommands(botCommands); err != nil {
		return fmt.Errorf("set my commands: %w", err)
	}

	return nil
}

type noopTelegramAPI struct {
	updates chan tgbotapi.Update
	once    sync.Once
}

func newNoopTelegramAPI() *noopTelegramAPI {
	return &noopTelegramAPI{
		updates: make(chan tgbotapi.Update),
	}
}

func (a *noopTelegramAPI) GetUpdatesChan(_ tgbotapi.UpdateConfig) tgbotapi.UpdatesChannel {
	return tgbotapi.UpdatesChannel(a.updates)
}

func (a *noopTelegramAPI) Send(_ tgbotapi.Chattable) (tgbotapi.Message, error) {
	return tgbotapi.Message{}, nil
}

func (a *noopTelegramAPI) Request(_ tgbotapi.Chattable) (*tgbotapi.APIResponse, error) {
	return &tgbotapi.APIResponse{Ok: true}, nil
}

func (a *noopTelegramAPI) StopReceivingUpdates() {
	a.once.Do(func() {
		close(a.updates)
	})
}
