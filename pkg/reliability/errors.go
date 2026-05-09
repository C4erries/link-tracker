package reliability

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"

	"github.com/sony/gobreaker/v2"
)

type StatusCodeError struct {
	Code int
}

func (e *StatusCodeError) Error() string {
	return fmt.Sprintf("reliability: http status %d", e.Code)
}

func IsTransportError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) {
		return false
	}
	if errors.Is(err, gobreaker.ErrOpenState) || errors.Is(err, gobreaker.ErrTooManyRequests) {
		return true
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var sce *StatusCodeError
	if errors.As(err, &sce) {
		return sce.Code >= 500 || sce.Code == 429
	}
	var netErr net.Error
	return errors.As(err, &netErr)
}

func isRetryableStatus(code int, allowed []int) bool {
	return slices.Contains(allowed, code)
}
