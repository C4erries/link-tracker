package kafkaconsumer

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/segmentio/kafka-go"
)

type Decoder[E any] interface {
	Decode(ctx context.Context, payload []byte) (E, error)
}

type Handler[E any] interface {
	Handle(ctx context.Context, event E) error
}

type Validator[E any] interface {
	Validate(event E) error
}

type MessageCommitter interface {
	CommitMessages(ctx context.Context, msgs ...kafka.Message) error
}

type Config struct {
	Brokers        []string
	Topic          string
	GroupID        string
	ClientID       string
	DialTimeout    time.Duration
	MaxWait        time.Duration
	CommitInterval time.Duration
	DLQTopic       string
	RetryPolicy    RetryPolicy
}

type Deps[E any] struct {
	Logger      *slog.Logger
	Decoder     Decoder[E]
	Handler     Handler[E]
	Validator   Validator[E]
	DLQ         DLQPublisher
	IsPermanent func(error) bool
}

type DependencyOverrides[E any] struct {
	Logger      *slog.Logger
	Reader      *kafka.Reader
	Committer   MessageCommitter
	Decoder     Decoder[E]
	Handler     Handler[E]
	Validator   Validator[E]
	DLQ         DLQPublisher
	RetryPolicy RetryPolicy
	IsPermanent func(error) bool
}

type Consumer[E any] struct {
	logger      *slog.Logger
	reader      *kafka.Reader
	committer   MessageCommitter
	decoder     Decoder[E]
	handler     Handler[E]
	validator   Validator[E]
	dlq         DLQPublisher
	retryPolicy RetryPolicy
	isPermanent func(error) bool
}

func New[E any](cfg Config, deps Deps[E]) (*Consumer[E], error) {
	if deps.Logger == nil {
		return nil, errors.New("logger is nil")
	}

	if deps.Decoder == nil {
		return nil, errors.New("decoder is nil")
	}

	if deps.Handler == nil {
		return nil, errors.New("handler is nil")
	}

	if len(cfg.Brokers) == 0 {
		return nil, errors.New("brokers are required")
	}

	dlq := deps.DLQ
	if dlq == nil {
		publisher, err := NewDLQPublisher(cfg.Brokers, cfg.DLQTopic)
		if err != nil {
			return nil, fmt.Errorf("create dlq publisher: %w", err)
		}

		dlq = publisher
	}

	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers: cfg.Brokers,
		GroupID: cfg.GroupID,
		Topic:   cfg.Topic,
		Dialer: &kafka.Dialer{
			ClientID: cfg.ClientID,
			Timeout:  cfg.DialTimeout,
		},
		MaxWait:        cfg.MaxWait,
		CommitInterval: cfg.CommitInterval,
	})

	isPermanent := deps.IsPermanent
	if isPermanent == nil {
		isPermanent = IsPermanentMessageError
	}

	return &Consumer[E]{
		logger:      deps.Logger,
		reader:      reader,
		committer:   reader,
		decoder:     deps.Decoder,
		handler:     deps.Handler,
		validator:   deps.Validator,
		dlq:         dlq,
		retryPolicy: cfg.RetryPolicy,
		isPermanent: isPermanent,
	}, nil
}

func NewWithDependencies[E any](deps DependencyOverrides[E]) (*Consumer[E], error) {
	if deps.Logger == nil {
		return nil, errors.New("logger is nil")
	}

	if deps.Committer == nil {
		return nil, errors.New("kafka committer is nil")
	}

	if deps.Handler == nil {
		return nil, errors.New("handler is nil")
	}

	if deps.Decoder == nil {
		return nil, errors.New("event decoder is nil")
	}

	if deps.DLQ == nil {
		return nil, errors.New("dlq publisher is nil")
	}

	isPermanent := deps.IsPermanent
	if isPermanent == nil {
		isPermanent = IsPermanentMessageError
	}

	return &Consumer[E]{
		logger:      deps.Logger,
		reader:      deps.Reader,
		committer:   deps.Committer,
		decoder:     deps.Decoder,
		handler:     deps.Handler,
		validator:   deps.Validator,
		dlq:         deps.DLQ,
		retryPolicy: deps.RetryPolicy,
		isPermanent: isPermanent,
	}, nil
}

func (c *Consumer[E]) Close() error {
	if c == nil {
		return nil
	}

	var closeErr error

	if c.reader != nil {
		if err := c.reader.Close(); err != nil {
			closeErr = errors.Join(closeErr, err)
		}
	}

	if c.dlq != nil {
		if err := c.dlq.Close(); err != nil {
			closeErr = errors.Join(closeErr, err)
		}
	}

	return closeErr
}

func (c *Consumer[E]) Run(ctx context.Context) error {
	if c == nil {
		return errors.New("consumer is nil")
	}

	if c.reader == nil {
		return errors.New("kafka reader is nil")
	}

	for {
		msg, err := c.reader.FetchMessage(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return nil
			}

			return fmt.Errorf("fetch message: %w", err)
		}

		if processErr := c.ProcessMessage(ctx, &msg); processErr != nil {
			return fmt.Errorf("process message: %w", processErr)
		}
	}
}

func (c *Consumer[E]) commitMessage(ctx context.Context, msg *kafka.Message) error {
	if msg == nil {
		return ErrKafkaMessageNil
	}

	if c.committer == nil {
		return errors.New("kafka committer is nil")
	}

	if err := c.committer.CommitMessages(ctx, *msg); err != nil {
		return fmt.Errorf(
			"commit message topic=%s partition=%d offset=%d: %w",
			msg.Topic,
			msg.Partition,
			msg.Offset,
			err,
		)
	}

	return nil
}
