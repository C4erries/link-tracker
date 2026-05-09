package memory

import (
	"context"
	"errors"
)

var ErrTransactorCallbackNil = errors.New("transactor callback is nil")

type NoopTransactor struct{}

func NewNoopTransactor() *NoopTransactor {
	return &NoopTransactor{}
}

func (tx *NoopTransactor) WithTx(ctx context.Context, fn func(context.Context) error) error {
	if fn == nil {
		return ErrTransactorCallbackNil
	}

	return fn(ctx)
}
