// Command server runs the elgo-lms HTTP API. Without elgo.yaml and without a
// complete environment it starts in Setup Mode and serves only the web
// installer, then switches to the application without a restart.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/librian1601/elgo-lms/backend/internal/app"
	"github.com/librian1601/elgo-lms/backend/internal/platform/config"
	"github.com/librian1601/elgo-lms/backend/internal/platform/redis"
)

// Build metadata populated at release time via -ldflags.
var (
	version   = "dev"
	commit    = "none"
	buildDate = "unknown"
)

const (
	shutdownTimeout = 15 * time.Second

	readHeaderTimeout = 5 * time.Second
	readTimeout       = 30 * time.Second
	writeTimeout      = 30 * time.Second
	idleTimeout       = 120 * time.Second
)

func main() {
	exitCode, handled := handleCLI(os.Args[1:], os.Stdout, os.Stderr)
	if handled {
		os.Exit(exitCode)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	// After the first signal, restore the default so a second one kills at once.
	context.AfterFunc(ctx, stop)

	err := run(ctx)
	stop()
	if err != nil {
		slog.Error("server stopped", slog.Any("error", err))
		os.Exit(1)
	}
}

func versionLine() string {
	return fmt.Sprintf("elgo-lms %s (commit %s, built %s)", version, commit, buildDate)
}

func handleCLI(args []string, stdout, stderr io.Writer) (exitCode int, handled bool) {
	flags := flag.NewFlagSet("elgo-lms", flag.ContinueOnError)
	flags.SetOutput(stderr)
	showVersion := flags.Bool("version", false, "print build version and exit")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0, true
		}
		return 2, true
	}
	if *showVersion {
		if _, err := fmt.Fprintln(stdout, versionLine()); err != nil {
			return 1, true
		}
		return 0, true
	}
	return 0, false
}

// run serves until ctx is cancelled, then shuts down: the HTTP server first,
// then the application of whichever mode is running at that moment.
func run(ctx context.Context) error {
	// The server is started from the repository root or from backend/.
	env, err := config.ReadEnvironment(config.Source{EnvFiles: []string{".env", "../.env"}})
	if err != nil {
		return err
	}
	srv, err := env.Server()
	if err != nil {
		return err
	}

	logger := newLogger(srv.AppEnv)
	slog.SetDefault(logger)
	redis.SetLogger(logger)

	application, err := app.Boot(ctx, app.Options{Env: env, Server: srv, Logger: logger})
	if err != nil {
		return err
	}

	server := &http.Server{
		Handler:           application.Handler(),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}

	var listenConfig net.ListenConfig
	listener, err := listenConfig.Listen(ctx, "tcp", fmt.Sprintf(":%d", srv.AppPort))
	if err != nil {
		return errors.Join(fmt.Errorf("listen: %w", err), closeApplication(ctx, application))
	}
	logger.Info("server listening",
		slog.String("version", version),
		slog.String("commit", commit),
		slog.String("addr", listener.Addr().String()),
		slog.String("env", srv.AppEnv),
		slog.String("mode", string(application.Mode())),
	)

	return serve(ctx, logger, server, listener, application)
}

func serve(ctx context.Context, logger *slog.Logger, server *http.Server, listener net.Listener, application *app.App) error {
	serveErr := make(chan error, 1)
	go func() { serveErr <- server.Serve(listener) }()

	var result error
	select {
	case err := <-serveErr:
		result = fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
		logger.Info("shutting down")
	}

	// ctx is already cancelled here, so shutdown needs its own deadline.
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		// Drop the remaining connections to release their database connections.
		result = errors.Join(result, fmt.Errorf("shutdown http server: %w", err), server.Close())
	} else {
		logger.Info("http server stopped")
	}
	// The quiz sweeper, the WebSocket hub, the event bus, the storage, Redis
	// and PostgreSQL, in that order, whether the application ran from the
	// start or replaced the installer.
	return errors.Join(result, application.Close(shutdownCtx))
}

func closeApplication(ctx context.Context, application *app.App) error {
	closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	return application.Close(closeCtx)
}

// newLogger writes JSON in production and text otherwise.
func newLogger(env string) *slog.Logger {
	if env == config.EnvProduction {
		return slog.New(slog.NewJSONHandler(os.Stdout, nil))
	}
	return slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))
}
