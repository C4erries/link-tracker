package app

import (
	"context"
	"errors"
)

var ErrTxNil = errors.New("tx is nil")

type Tx interface {
	WithTx(context.Context, func(context.Context) error) error
}
