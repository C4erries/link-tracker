package telegram

import (
	"errors"
	"fmt"
	"log/slog"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/config"
)

type BotAPI interface {
	GetUpdatesChan(tgbotapi.UpdateConfig) tgbotapi.UpdatesChannel
	Send(tgbotapi.Chattable) (tgbotapi.Message, error)
	Request(tgbotapi.Chattable) (*tgbotapi.APIResponse, error)
	StopReceivingUpdates()
}

type newTelegramAPIFunc func(token string) (BotAPI, error)

func defaultNewTelegramAPI(token string) (BotAPI, error) {
	return tgbotapi.NewBotAPI(token)
}

type Client struct {
	bot            BotAPI
	logger         *slog.Logger
	pollTimeoutSec int
}

func NewClient(cfg config.Config, logger *slog.Logger) (*Client, error) {
	return NewClientWithFactory(cfg, logger, defaultNewTelegramAPI)
}

func NewClientWithFactory(cfg config.Config, logger *slog.Logger, factory newTelegramAPIFunc) (*Client, error) {
	if logger == nil {
		return nil, errors.New("logger is nil")
	}

	if cfg.Token == "" {
		return nil, errors.New("token is empty")
	}

	if factory == nil {
		return nil, errors.New("factory is nil")
	}

	if cfg.PollTimeoutSec <= 0 {
		logger.Warn(
			"config poll timeout less 1 sec, setting default",
			slog.Int("config_poll_timeout", cfg.PollTimeoutSec),
			slog.Int("default_poll_timeout", config.DefaultPollTimeoutSec),
		)
		cfg.PollTimeoutSec = config.DefaultPollTimeoutSec
	}

	api, err := factory(cfg.Token)
	if err != nil {
		return nil, fmt.Errorf("create telegram api: %w", err)
	}

	client := &Client{bot: api, logger: logger, pollTimeoutSec: cfg.PollTimeoutSec}
	logger.Info(
		"client creation success",
		slog.Int("poll_timeout_sec", client.pollTimeoutSec),
	)

	return client, nil
}

func (c *Client) GetUpdates(offset int) (tgbotapi.UpdatesChannel, error) {
	u := tgbotapi.NewUpdate(offset)
	u.Timeout = c.pollTimeoutSec

	updates := c.bot.GetUpdatesChan(u)

	return updates, nil
}

func (c *Client) SendMessage(om OutgoingMessage) error {
	c.logger.Debug(
		"sending message",
		slog.Int64("chat_id", om.ChatID),
	)

	tgMsg := tgbotapi.NewMessage(om.ChatID, om.Text)

	_, err := c.bot.Send(tgMsg)

	return err
}

func (c *Client) StopReceivingUpdates() {
	c.bot.StopReceivingUpdates()
}

func (c *Client) SetMyCommands(registry *CommandRegistry) error {
	if registry == nil {
		return ErrCommandRegistryNil
	}

	commands := registry.ListCommands()
	if len(commands) == 0 {
		return ErrCommandRegistryEmpty
	}

	botCommands := []tgbotapi.BotCommand{}

	for _, command := range commands {
		botCommands = append(botCommands, tgbotapi.BotCommand{
			Command:     command.Type.String(),
			Description: command.Spec.Description,
		})
	}

	_, err := c.bot.Request(tgbotapi.NewSetMyCommands(botCommands...))
	if err != nil {
		return fmt.Errorf("telegram set commands request: %w", err)
	}

	c.logger.Info(
		"set commands success",
		slog.Int("commands_count", len(botCommands)),
	)

	return nil
}
