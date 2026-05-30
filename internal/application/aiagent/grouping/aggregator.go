package grouping

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/application/aiagent/ports"
	"gitlab.education.tbank.ru/backend-academy-go-2025/homeworks/link-tracker/internal/domain/aiagent/prioritizer"
)

type Config struct {
	Window  time.Duration
	MaxSize int
}

type Publisher interface {
	Publish(ctx context.Context, upd ports.ProcessedUpdate) error
}

type Timer interface {
	C() <-chan time.Time
	Stop() bool
}

type realTimer struct{ t *time.Timer }

func (r realTimer) C() <-chan time.Time { return r.t.C }
func (r realTimer) Stop() bool          { return r.t.Stop() }

func newRealTimer(d time.Duration) Timer { return realTimer{time.NewTimer(d)} }

type bucket struct {
	updates []ports.ProcessedUpdate
	timer   Timer
	epoch   uint64
}

const chanBuffer = 256

type submitMsg struct {
	chatID int64
	upd    ports.ProcessedUpdate
}

type flushMsg struct {
	chatID int64
	epoch  uint64
}

type Aggregator struct {
	submitCh  chan submitMsg
	flushCh   chan flushMsg
	closeCh   chan struct{}
	doneCh    chan struct{}
	cfg       Config
	publisher Publisher
	logger    *slog.Logger
	newTimer  func(time.Duration) Timer
	closeErr  error
}

func New(cfg Config, publisher Publisher, logger *slog.Logger) *Aggregator {
	return NewWithTimer(cfg, publisher, logger, newRealTimer)
}

func NewWithTimer(cfg Config, publisher Publisher, logger *slog.Logger, newTimer func(time.Duration) Timer) *Aggregator {
	a := &Aggregator{
		submitCh:  make(chan submitMsg, chanBuffer),
		flushCh:   make(chan flushMsg, chanBuffer),
		closeCh:   make(chan struct{}),
		doneCh:    make(chan struct{}),
		cfg:       cfg,
		publisher: publisher,
		logger:    logger,
		newTimer:  newTimer,
	}
	go a.loop()
	return a
}

func (a *Aggregator) Submit(ctx context.Context, upd ports.ProcessedUpdate) {
	if a.cfg.Window == 0 {
		if err := a.publisher.Publish(ctx, upd); err != nil {
			a.logger.ErrorContext(ctx, "grouping: passthrough publish failed", slog.Any("err", err))
		}
		return
	}

	for _, chatID := range upd.TgChatIDs {
		select {
		case <-a.closeCh:
			a.logger.WarnContext(ctx, "grouping: submit after close, dropped",
				slog.Int64("linkId", upd.LinkID),
				slog.Int64("chatID", chatID),
			)
			return
		default:
		}

		perChat := upd
		perChat.TgChatIDs = []int64{chatID}
		msg := submitMsg{chatID: chatID, upd: perChat}
		select {
		case a.submitCh <- msg:
		case <-a.closeCh:
			a.logger.WarnContext(ctx, "grouping: submit after close, dropped",
				slog.Int64("linkId", upd.LinkID),
				slog.Int64("chatID", chatID),
			)
			return
		}
	}
}

// Close flushes all pending buckets synchronously and returns the first
// publish error observed during shutdown (if any)
func (a *Aggregator) Close() error {
	close(a.closeCh)
	<-a.doneCh
	return a.closeErr
}

func (a *Aggregator) loop() {
	defer close(a.doneCh)

	var nextEpoch uint64
	buckets := make(map[int64]*bucket)
	ctx := context.Background()

	for {
		select {
		case msg := <-a.submitCh:
			_ = a.handleSubmit(ctx, buckets, msg, &nextEpoch)
		case msg := <-a.flushCh:
			_ = a.handleFlush(ctx, buckets, msg)
		case <-a.closeCh:
			a.recordCloseErr(a.drainSubmits(ctx, buckets, &nextEpoch))
			a.recordCloseErr(a.flushAll(ctx, buckets))
			return
		}
	}
}

func (a *Aggregator) recordCloseErr(err error) {
	if err != nil && a.closeErr == nil {
		a.closeErr = err
	}
}

func (a *Aggregator) handleSubmit(ctx context.Context, buckets map[int64]*bucket, msg submitMsg, nextEpoch *uint64) error {
	b, exists := buckets[msg.chatID]
	if !exists {
		*nextEpoch++
		epoch := *nextEpoch
		t := a.newTimer(a.cfg.Window)
		b = &bucket{timer: t, epoch: epoch}
		buckets[msg.chatID] = b

		chatID := msg.chatID
		go func() {
			select {
			case <-t.C():
				select {
				case a.flushCh <- flushMsg{chatID: chatID, epoch: epoch}:
				case <-a.doneCh:
				}
			case <-a.doneCh:
			}
		}()
	}

	b.updates = append(b.updates, msg.upd)

	if a.cfg.MaxSize > 0 && len(b.updates) >= a.cfg.MaxSize {
		b.timer.Stop()
		updates := b.updates
		delete(buckets, msg.chatID)
		return a.publish(ctx, msg.chatID, updates)
	}

	return nil
}

func (a *Aggregator) drainSubmits(ctx context.Context, buckets map[int64]*bucket, nextEpoch *uint64) error {
	var firstErr error
	for {
		select {
		case msg := <-a.submitCh:
			if err := a.handleSubmit(ctx, buckets, msg, nextEpoch); err != nil && firstErr == nil {
				firstErr = err
			}
		default:
			return firstErr
		}
	}
}

func (a *Aggregator) flushAll(ctx context.Context, buckets map[int64]*bucket) error {
	var firstErr error
	for chatID, b := range buckets {
		b.timer.Stop()
		if err := a.publish(ctx, chatID, b.updates); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (a *Aggregator) handleFlush(ctx context.Context, buckets map[int64]*bucket, msg flushMsg) error {
	b, ok := buckets[msg.chatID]
	if !ok || b.epoch != msg.epoch {
		return nil
	}
	delete(buckets, msg.chatID)
	return a.publish(ctx, msg.chatID, b.updates)
}

func (a *Aggregator) publish(ctx context.Context, chatID int64, updates []ports.ProcessedUpdate) error {
	if len(updates) == 0 {
		return nil
	}

	var merged ports.ProcessedUpdate
	if len(updates) == 1 {
		merged = updates[0]
	} else {
		commonSource := commonField(updates, func(u ports.ProcessedUpdate) string { return u.Source })
		commonKind := commonField(updates, func(u ports.ProcessedUpdate) string { return u.Kind })
		commonTitle := commonField(updates, func(u ports.ProcessedUpdate) string { return u.Title })
		commonAuthor := commonField(updates, func(u ports.ProcessedUpdate) string { return u.Author })
		commonCreatedAt := commonField(updates, func(u ports.ProcessedUpdate) string { return u.CreatedAt })
		commonLinkURL := commonField(updates, func(u ports.ProcessedUpdate) string { return u.LinkURL })

		prio := prioritizer.PriorityLow
		for _, u := range updates {
			prio = prioritizer.MaxPriority(prio, u.Priority)
		}

		merged = ports.ProcessedUpdate{
			LinkID:      updates[0].LinkID,
			Description: buildGroupedBody(updates, commonTitle, commonAuthor, commonCreatedAt, commonLinkURL),
			TgChatIDs:   []int64{chatID},
			Priority:    prio,
			Source:      commonSource,
			Kind:        commonKind,
			Title:       commonTitle,
			Author:      commonAuthor,
			CreatedAt:   commonCreatedAt,
			LinkURL:     commonLinkURL,
			Count:       len(updates),
		}
	}

	if err := a.publisher.Publish(ctx, merged); err != nil {
		a.logger.ErrorContext(ctx, "grouping: publish failed",
			slog.Int64("chatID", chatID),
			slog.Any("err", err),
		)
		return fmt.Errorf("publish processed update: %w", err)
	}
	return nil
}

func commonField(updates []ports.ProcessedUpdate, fn func(ports.ProcessedUpdate) string) string {
	if len(updates) == 0 {
		return ""
	}
	first := fn(updates[0])
	if first == "" {
		return ""
	}
	for _, u := range updates[1:] {
		if fn(u) != first {
			return ""
		}
	}
	return first
}

func buildGroupedBody(updates []ports.ProcessedUpdate, commonTitle, commonAuthor, commonCreatedAt, commonLinkURL string) string {
	blocks := make([]string, 0, len(updates))
	for i, u := range updates {
		var lines []string

		if u.Title != "" && u.Title != commonTitle {
			lines = append(lines, fmt.Sprintf("%d. %s", i+1, u.Title))
			if u.Description != "" {
				lines = append(lines, "   "+u.Description)
			}
		} else {
			lines = append(lines, fmt.Sprintf("%d. %s", i+1, u.Description))
		}

		var meta []string
		if u.CreatedAt != "" && u.CreatedAt != commonCreatedAt {
			meta = append(meta, u.CreatedAt)
		}
		if u.Author != "" && u.Author != commonAuthor {
			meta = append(meta, u.Author)
		}
		if u.LinkURL != "" && u.LinkURL != commonLinkURL {
			meta = append(meta, u.LinkURL)
		}
		if len(meta) > 0 {
			lines = append(lines, "   "+strings.Join(meta, " · "))
		}

		blocks = append(blocks, strings.Join(lines, "\n"))
	}
	return strings.Join(blocks, "\n\n")
}
