package appruntime

import (
	"context"
	"errors"
)

func ComposeRunFuncs(funcs ...RunFunc) RunFunc {
	runs := make([]RunFunc, 0, len(funcs))
	for _, run := range funcs {
		if run != nil {
			runs = append(runs, run)
		}
	}

	switch len(runs) {
	case 0:
		return func(ctx context.Context) error {
			if ctx == nil {
				return errors.New("context is nil")
			}

			<-ctx.Done()

			return ctx.Err()
		}
	case 1:
		return runs[0]
	}

	return func(ctx context.Context) error {
		if ctx == nil {
			return errors.New("context is nil")
		}

		runCtx, cancel := context.WithCancel(ctx)
		defer cancel()

		errCh := make(chan error, len(runs))
		for _, run := range runs {
			go func() {
				errCh <- run(runCtx)
			}()
		}

		joinedErr := <-errCh

		cancel()

		for i := 1; i < len(runs); i++ {
			err := <-errCh
			if err == nil || errors.Is(err, context.Canceled) {
				continue
			}

			if joinedErr == nil || errors.Is(joinedErr, context.Canceled) {
				joinedErr = err
				continue
			}

			joinedErr = errors.Join(joinedErr, err)
		}

		return joinedErr
	}
}

func JoinClosers(closers ...func() error) func() error {
	filtered := make([]func() error, 0, len(closers))
	for _, closer := range closers {
		if closer != nil {
			filtered = append(filtered, closer)
		}
	}

	if len(filtered) == 0 {
		return nil
	}

	return func() error {
		var joinedErr error

		for i := len(filtered) - 1; i >= 0; i-- {
			if err := filtered[i](); err != nil {
				joinedErr = errors.Join(joinedErr, err)
			}
		}

		return joinedErr
	}
}
