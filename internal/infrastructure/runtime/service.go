package appruntime

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	nethttp "net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"google.golang.org/grpc"
)

const serverShutdownTimeout = 5 * time.Second

type RunFunc func(ctx context.Context) error

type Spec struct {
	RunnerName      string
	CanceledMessage string
	HTTPServer      *nethttp.Server
	MetricsServer   *nethttp.Server
	GRPCServer      *grpc.Server
	GRPCAddr        string
	PreRun          RunFunc
	Run             RunFunc
	Close           func() error
}

func Run(baseLogger *slog.Logger, spec *Spec) error {
	if err := validateSpec(baseLogger, spec); err != nil {
		return err
	}

	logger := baseLogger.With(slog.String("component", "bootstrap"))

	defer closeResources(logger, spec.Close)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	httpServerErrCh := startHTTPServer(spec.HTTPServer, stop)
	metricsServerErrCh := startHTTPServer(spec.MetricsServer, stop)

	grpcListener, grpcServerErrCh, err := startGRPCServer(spec.GRPCServer, spec.GRPCAddr, stop)
	if err != nil {
		return err
	}

	if grpcListener != nil {
		defer func() { _ = grpcListener.Close() }()
	}

	runErr := runPipeline(ctx, spec.PreRun, spec.Run)

	shutdownCtx, cancel := context.WithTimeout(context.Background(), serverShutdownTimeout)
	defer cancel()

	shutdownHTTPServer(shutdownCtx, spec.HTTPServer, logger)
	shutdownHTTPServer(shutdownCtx, spec.MetricsServer, logger)
	shutdownGRPCServer(spec.GRPCServer, logger)

	if httpErr := drainServerErr(httpServerErrCh); httpErr != nil {
		return fmt.Errorf("http server run: %w", httpErr)
	}

	if metricsErr := drainServerErr(metricsServerErrCh); metricsErr != nil {
		return fmt.Errorf("metrics server run: %w", metricsErr)
	}

	if grpcErr := drainServerErr(grpcServerErrCh); grpcErr != nil {
		return fmt.Errorf("grpc server run: %w", grpcErr)
	}

	return finishRun(logger, spec.RunnerName, spec.CanceledMessage, runErr)
}

func validateSpec(baseLogger *slog.Logger, spec *Spec) error {
	if baseLogger == nil {
		return errors.New("base logger is nil")
	}

	if spec == nil {
		return errors.New("spec is nil")
	}

	if spec.Run == nil {
		return errors.New("run function is nil")
	}

	if spec.GRPCServer != nil && strings.TrimSpace(spec.GRPCAddr) == "" {
		return errors.New("grpc server is configured but grpc address is empty")
	}

	return nil
}

func runPipeline(ctx context.Context, preRun, run RunFunc) error {
	if preRun != nil {
		if err := preRun(ctx); err != nil {
			return err
		}
	}

	return run(ctx)
}

func closeResources(logger *slog.Logger, closeFn func() error) {
	if closeFn == nil {
		return
	}

	if err := closeFn(); err != nil {
		logger.Error("container close failed", slog.String("error", err.Error()))
	}
}

func startHTTPServer(server *nethttp.Server, stop context.CancelFunc) <-chan error {
	errCh := make(chan error, 1)
	if server == nil {
		return errCh
	}

	go func() {
		serveErr := server.ListenAndServe()
		if serveErr == nil || errors.Is(serveErr, nethttp.ErrServerClosed) {
			return
		}

		errCh <- serveErr

		stop()
	}()

	return errCh
}

func startGRPCServer(server *grpc.Server, addr string, stop context.CancelFunc) (net.Listener, <-chan error, error) {
	errCh := make(chan error, 1)
	if server == nil {
		return nil, errCh, nil
	}

	var lc net.ListenConfig

	listener, err := lc.Listen(context.Background(), "tcp", addr)
	if err != nil {
		return nil, nil, fmt.Errorf("listen grpc server: %w", err)
	}

	go func() {
		serveErr := server.Serve(listener)
		if serveErr == nil || errors.Is(serveErr, grpc.ErrServerStopped) {
			return
		}

		errCh <- serveErr

		stop()
	}()

	return listener, errCh, nil
}

func shutdownHTTPServer(ctx context.Context, server *nethttp.Server, logger *slog.Logger) {
	if server == nil {
		return
	}

	if err := server.Shutdown(ctx); err != nil && !errors.Is(err, context.Canceled) {
		logger.Error("http server shutdown failed", slog.String("error", err.Error()))
	}
}

func shutdownGRPCServer(server *grpc.Server, logger *slog.Logger) {
	if server == nil {
		return
	}

	done := make(chan struct{})

	go func() {
		server.GracefulStop()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(serverShutdownTimeout):
		logger.Warn("grpc graceful stop timeout, forcing stop")
		server.Stop()
	}
}

func drainServerErr(ch <-chan error) error {
	select {
	case err := <-ch:
		return err
	default:
		return nil
	}
}

func finishRun(logger *slog.Logger, runnerName, canceledMessage string, runErr error) error {
	if runErr == nil {
		return nil
	}

	if errors.Is(runErr, context.Canceled) {
		if strings.TrimSpace(canceledMessage) != "" {
			logger.Info(canceledMessage)
		}

		return nil
	}

	normalizedRunnerName := strings.TrimSpace(runnerName)
	if normalizedRunnerName == "" {
		normalizedRunnerName = "runner"
	}

	return fmt.Errorf("%s run: %w", normalizedRunnerName, runErr)
}
