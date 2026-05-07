package memory

import (
	"context"
	"errors"
)

var ErrTxCallbackNil = errors.New("tx callback is nil")

type NoopTx struct{}

func NewNoopTx() *NoopTx {
	return &NoopTx{}
}

func (tx *NoopTx) WithTx(ctx context.Context, fn func(context.Context) error) error {
	if fn == nil {
		return ErrTxCallbackNil
	}

	return fn(ctx)
}
