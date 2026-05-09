package client

import (
	"errors"
	"fmt"
	"log/slog"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/infrastructure/bot/config"
)

var ErrCommandsEmpty = errors.New("commands are empty")

type BotAPI interface {
	GetUpdatesChan(tgbotapi.UpdateConfig) tgbotapi.UpdatesChannel
	Send(tgbotapi.Chattable) (tgbotapi.Message, error)
	Request(tgbotapi.Chattable) (*tgbotapi.APIResponse, error)
	StopReceivingUpdates()
}

type newTelegramAPIFunc func(token string) (BotAPI, error)

func defaultNewTelegramAPI(token string) (BotAPI, error) {
	api, err := tgbotapi.NewBotAPI(token)
	if err != nil {
		return nil, fmt.Errorf("new telegram bot api: %w", err)
	}

	return api, nil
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

	if cfg.Telegram.Token == "" {
		return nil, errors.New("token is empty")
	}

	if factory == nil {
		return nil, errors.New("factory is nil")
	}

	if cfg.Telegram.PollTimeoutSec <= 0 {
		logger.Warn(
			"config poll timeout less 1 sec, setting default",
			slog.Int("config_poll_timeout", cfg.Telegram.PollTimeoutSec),
			slog.Int("default_poll_timeout", config.DefaultPollTimeoutSec),
		)
		cfg.Telegram.PollTimeoutSec = config.DefaultPollTimeoutSec
	}

	api, err := factory(cfg.Telegram.Token)
	if err != nil {
		return nil, fmt.Errorf("create telegram api: %w", err)
	}

	client := &Client{bot: api, logger: logger, pollTimeoutSec: cfg.Telegram.PollTimeoutSec}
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

	if _, err := c.bot.Send(tgMsg); err != nil {
		return fmt.Errorf("telegram send: %w", err)
	}

	return nil
}

func (c *Client) StopReceivingUpdates() {
	c.bot.StopReceivingUpdates()
}

func (c *Client) SetMyCommands(commands []tgbotapi.BotCommand) error {
	if len(commands) == 0 {
		return ErrCommandsEmpty
	}

	_, err := c.bot.Request(tgbotapi.NewSetMyCommands(commands...))
	if err != nil {
		return fmt.Errorf("telegram set commands request: %w", err)
	}

	c.logger.Info(
		"set commands success",
		slog.Int("commands_count", len(commands)),
	)

	return nil
}
