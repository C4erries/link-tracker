package app

import (
	"context"
	"errors"
)

var ErrTransactorNil = errors.New("transactor is nil")

type Transactor interface {
	WithTx(context.Context, func(context.Context) error) error
}
