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
	"github.com/librian1601/elgo-lms/backend/internal/modules/installer"
	"github.com/librian1601/elgo-lms/backend/internal/platform/config"
	"github.com/librian1601/elgo-lms/backend/internal/platform/db"
	"github.com/librian1601/elgo-lms/backend/internal/platform/redis"
)

// Build metadata populated at release time via -ldflags.
var (
	version   = "dev"
	commit    = "none"
	buildDate = "unknown"
)

// envFiles are looked for from the repository root and from backend/.
var envFiles = []string{".env", "../.env"}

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

	if isService, err := runService(); isService || err != nil {
		if err != nil {
			slog.Error("server stopped", slog.Any("error", err))
			os.Exit(1)
		}
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	// After the first signal, restore the default so a second one kills at once.
	context.AfterFunc(ctx, stop)

	err := run(ctx, os.Stdout)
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
	if len(args) > 0 {
		switch args[0] {
		case "migrate":
			return handleMigrateCLI(args[1:], stdout, stderr), true
		case "backup":
			return handleBackupCLI(args[1:], stdout, stderr), true
		case "restore":
			return handleRestoreCLI(args[1:], stdout, stderr), true
		}
	}

	flags := flag.NewFlagSet("elgo-lms", flag.ContinueOnError)
	flags.SetOutput(stderr)
	showVersion := flags.Bool("version", false, "print build version and exit")
	dataDir := flags.String("data-dir", "", "directory to run in, where elgo.yaml, .env and ./data are (default: the current one)")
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
	if *dataDir != "" {
		if err := os.Chdir(*dataDir); err != nil {
			return commandError(stderr, "elgo-lms", err), true
		}
	}
	return 0, false
}

func writef(w io.Writer, format string, args ...any) error {
	_, err := fmt.Fprintf(w, format, args...)
	return err
}

func handleMigrateCLI(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 || (args[0] != "up" && args[0] != "status") {
		if err := writef(stderr, "usage: elgo-lms migrate <up|status>\n"); err != nil {
			return 1
		}
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	env, err := config.ReadEnvironment(config.Source{EnvFiles: envFiles})
	if err != nil {
		if wErr := writef(stderr, "migrate: read config: %v\n", err); wErr != nil {
			return 1
		}
		return 1
	}
	databaseURL, ok := env.EnvDatabaseURL()
	if !ok {
		cfg, cfgErr := env.Config()
		if cfgErr != nil || cfg.DatabaseURL == "" {
			if wErr := writef(stderr, "migrate: DATABASE_URL is required\n"); wErr != nil {
				return 1
			}
			return 1
		}
		databaseURL = cfg.DatabaseURL
	}

	pool, err := db.Open(ctx, databaseURL)
	if err != nil {
		if wErr := writef(stderr, "migrate: connect database: %v\n", err); wErr != nil {
			return 1
		}
		return 1
	}
	defer pool.Close()

	switch args[0] {
	case "up":
		applied, migErr := installer.MigrateUp(ctx, pool, slog.New(slog.NewTextHandler(stderr, nil)))
		if migErr != nil {
			if wErr := writef(stderr, "migrate up: %v\n", migErr); wErr != nil {
				return 1
			}
			return 1
		}
		if err = writef(stdout, "migrations applied: %d\n", applied); err != nil {
			return 1
		}
		return 0
	case "status":
		entries, stErr := installer.MigrationStatus(ctx, pool)
		if stErr != nil {
			if wErr := writef(stderr, "migrate status: %v\n", stErr); wErr != nil {
				return 1
			}
			return 1
		}
		for _, entry := range entries {
			if err = writef(stdout, "%05d\t%s\t%s\n", entry.Version, entry.State, entry.Source); err != nil {
				return 1
			}
		}
		return 0
	default:
		return 2
	}
}

// run serves until ctx is cancelled, then shuts down: the HTTP server first,
// then the application of whichever mode is running at that moment. The log and
// the setup token go to out.
func run(ctx context.Context, out io.Writer) error {
	// The server is started from the repository root or from backend/.
	env, err := config.ReadEnvironment(config.Source{EnvFiles: envFiles})
	if err != nil {
		return err
	}
	srv, err := env.Server()
	if err != nil {
		return err
	}

	logger := newLogger(srv.AppEnv, out)
	slog.SetDefault(logger)
	redis.SetLogger(logger)

	application, err := app.Boot(ctx, app.Options{
		Env: env, Server: srv, Logger: logger, Version: version, Commit: commit, Banner: out,
	})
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

	return serve(ctx, logger, server, listener, application, srv.DrainDelay)
}

func serve(ctx context.Context, logger *slog.Logger, server *http.Server, listener net.Listener, application *app.App, drainDelay time.Duration) error {
	serveErr := make(chan error, 1)
	go func() { serveErr <- server.Serve(listener) }()

	var result error
	select {
	case err := <-serveErr:
		result = fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
		logger.Info("shutting down")
		drainCtx, cancelDrain := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		application.StartDraining(drainCtx)
		cancelDrain()
		if drainDelay > 0 {
			logger.Info("waiting for load balancer drain", slog.Duration("drain_delay", drainDelay))
			time.Sleep(drainDelay)
		}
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
func newLogger(env string, out io.Writer) *slog.Logger {
	if env == config.EnvProduction {
		return slog.New(slog.NewJSONHandler(out, nil))
	}
	return slog.New(slog.NewTextHandler(out, &slog.HandlerOptions{Level: slog.LevelDebug}))
}
