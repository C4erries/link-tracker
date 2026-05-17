package kafkaconsumer

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/segmentio/kafka-go"
)

type messageWriter interface {
	WriteMessages(ctx context.Context, msgs ...kafka.Message) error
	Close() error
}

type DLQPublisher interface {
	Publish(ctx context.Context, msg *kafka.Message, cause error) error
	Close() error
}

type KafkaDLQPublisher struct {
	writer messageWriter
}

func NewDLQPublisher(brokers []string, topic string) (*KafkaDLQPublisher, error) {
	writer := &kafka.Writer{
		Addr:         kafka.TCP(brokers...),
		Topic:        topic,
		RequiredAcks: kafka.RequireAll,
		Async:        false,
		Balancer:     &kafka.Hash{},
	}

	return &KafkaDLQPublisher{writer: writer}, nil
}

func (p *KafkaDLQPublisher) Publish(ctx context.Context, msg *kafka.Message, cause error) error {
	if p == nil || p.writer == nil {
		return errors.New("dlq publisher is nil")
	}

	dlqMsg := kafka.Message{
		Key:     msg.Key,
		Value:   msg.Value,
		Headers: buildDLQHeaders(msg, cause),
		Time:    time.Now(),
	}

	if err := p.writer.WriteMessages(ctx, dlqMsg); err != nil {
		return fmt.Errorf("write dlq message: %w", err)
	}

	return nil
}

func (p *KafkaDLQPublisher) Close() error {
	if p == nil || p.writer == nil {
		return nil
	}

	if err := p.writer.Close(); err != nil {
		return fmt.Errorf("close dlq writer: %w", err)
	}

	return nil
}

const dlqExtraHeadersCount = 8

func buildDLQHeaders(msg *kafka.Message, cause error) []kafka.Header {
	headers := make([]kafka.Header, 0, len(msg.Headers)+dlqExtraHeadersCount)

	headers = append(headers, msg.Headers...)

	headers = append(headers,
		kafka.Header{
			Key:   "x-original-topic",
			Value: []byte(msg.Topic),
		},
		kafka.Header{
			Key:   "x-original-partition",
			Value: []byte(strconv.Itoa(msg.Partition)),
		},
		kafka.Header{
			Key:   "x-original-offset",
			Value: []byte(strconv.FormatInt(msg.Offset, 10)),
		},
		kafka.Header{
			Key:   "x-error-message",
			Value: []byte(cause.Error()),
		},
		kafka.Header{
			Key:   "x-failed-at",
			Value: []byte(time.Now().UTC().Format(time.RFC3339)),
		},
	)

	return headers
}
