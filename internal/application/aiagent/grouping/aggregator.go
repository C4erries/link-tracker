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
		msg := submitMsg{
			chatID: chatID,
			upd: ports.ProcessedUpdate{
				LinkID:      upd.LinkID,
				Description: upd.Description,
				TgChatIDs:   []int64{chatID},
				Priority:    upd.Priority,
			},
		}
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

// Close flushes all pending buckets synchronously and wait until done
func (a *Aggregator) Close() error {
	close(a.closeCh)
	<-a.doneCh
	return nil
}

func (a *Aggregator) loop() {
	defer close(a.doneCh)

	var nextEpoch uint64
	buckets := make(map[int64]*bucket)
	ctx := context.Background()

	for {
		select {
		case msg := <-a.submitCh:
			a.handleSubmit(ctx, buckets, msg, &nextEpoch)
		case msg := <-a.flushCh:
			a.handleFlush(ctx, buckets, msg)
		case <-a.closeCh:
			a.drainSubmits(ctx, buckets, &nextEpoch)
			a.flushAll(ctx, buckets)
			return
		}
	}
}

func (a *Aggregator) handleSubmit(ctx context.Context, buckets map[int64]*bucket, msg submitMsg, nextEpoch *uint64) {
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
		a.publish(ctx, msg.chatID, updates)
	}
}

func (a *Aggregator) drainSubmits(ctx context.Context, buckets map[int64]*bucket, nextEpoch *uint64) {
	for {
		select {
		case msg := <-a.submitCh:
			a.handleSubmit(ctx, buckets, msg, nextEpoch)
		default:
			return
		}
	}
}

func (a *Aggregator) flushAll(ctx context.Context, buckets map[int64]*bucket) {
	for chatID, b := range buckets {
		b.timer.Stop()
		a.publish(ctx, chatID, b.updates)
	}
}

func (a *Aggregator) handleFlush(ctx context.Context, buckets map[int64]*bucket, msg flushMsg) {
	b, ok := buckets[msg.chatID]
	if !ok || b.epoch != msg.epoch {
		return
	}
	delete(buckets, msg.chatID)
	a.publish(ctx, msg.chatID, b.updates)
}

func (a *Aggregator) publish(ctx context.Context, chatID int64, updates []ports.ProcessedUpdate) {
	if len(updates) == 0 {
		return
	}

	var merged ports.ProcessedUpdate
	if len(updates) == 1 {
		merged = updates[0]
	} else {
		lines := make([]string, len(updates))
		prio := prioritizer.PriorityLow
		for i, u := range updates {
			lines[i] = fmt.Sprintf("%d. %s", i+1, u.Description)
			prio = prioritizer.MaxPriority(prio, prioritizer.Priority(u.Priority))
		}
		merged = ports.ProcessedUpdate{
			LinkID:      updates[0].LinkID,
			Description: strings.Join(lines, "\n"),
			TgChatIDs:   []int64{chatID},
			Priority:    ports.Priority(prio),
		}
	}

	if err := a.publisher.Publish(ctx, merged); err != nil {
		a.logger.ErrorContext(ctx, "grouping: publish failed",
			slog.Int64("chatID", chatID),
			slog.Any("err", err),
		)
	}
}
