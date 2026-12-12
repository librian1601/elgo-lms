package app

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"sync"

	"github.com/librian1601/elgo-lms/backend/internal/modules/installer"
	"github.com/librian1601/elgo-lms/backend/internal/platform/config"
	"github.com/librian1601/elgo-lms/backend/internal/platform/httpserver"
)

// errShuttingDown refuses to start Live Mode once Close has run.
var errShuttingDown = errors.New("app: the server is shutting down")

// Options configure Boot.
type Options struct {
	Env    config.Environment
	Server config.Server
	Logger *slog.Logger
	// Banner receives the Setup Mode banner with the setup token; nil means
	// standard output.
	Banner io.Writer
}

// App serves either the application (Live Mode) or the web installer (Setup
// Mode), and moves from the installer to the application when an
// installation completes.
type App struct {
	handler *httpserver.SwitchableHandler
	logger  *slog.Logger
	// baseCtx is the context of Boot, which outlives the request that
	// completes an installation.
	baseCtx context.Context //nolint:containedctx // the application outlives every request

	mu     sync.Mutex
	mode   config.Mode
	live   *Live
	closed bool
}

// Boot starts the mode that opts.Env calls for.
func Boot(ctx context.Context, opts Options) (*App, error) {
	a := &App{logger: opts.Logger, baseCtx: ctx, mode: opts.Env.Mode()}
	if a.mode == config.ModeLive {
		cfg, err := opts.Env.Config()
		if err != nil {
			return nil, err
		}
		live, err := BuildLive(ctx, cfg, a.logger)
		if err != nil {
			return nil, err
		}
		a.live = live
		a.handler = httpserver.NewSwitchableHandler(live.Handler())
		return a, nil
	}

	setup, err := a.setupHandler(opts)
	if err != nil {
		return nil, err
	}
	a.handler = httpserver.NewSwitchableHandler(setup)
	return a, nil
}

func (a *App) setupHandler(opts Options) (http.Handler, error) {
	value := opts.Server.SetupToken
	fromEnv := value != ""
	if !fromEnv {
		generated, err := installer.GenerateToken(rand.Reader)
		if err != nil {
			return nil, err
		}
		value = generated
	}
	token, err := installer.NewToken(value)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", config.SetupTokenEnv, err)
	}

	service := installer.NewService(installer.Dependencies{
		Env: opts.Env, Server: opts.Server, Modules: modules{}, Activator: a, Logger: a.logger,
	})
	handler := installer.NewRouter(installer.RouterOptions{
		Service: service, Token: token, Limiter: installer.NewFailureLimiter(installer.MaxTokenFailures, installer.FailureWindow),
		FrontendOrigin: opts.Server.FrontendOrigin, Logger: a.logger,
	})

	installURL := opts.Server.FrontendOrigin + "/install"
	a.logger.Warn("not installed: serving the web installer only (Setup Mode)",
		slog.String("install_url", installURL), slog.String("config_path", opts.Env.ConfigPath()))
	banner := opts.Banner
	if banner == nil {
		banner = os.Stdout
	}
	if err = installer.PrintBanner(banner, installURL, value, fromEnv); err != nil {
		return nil, err
	}
	return handler, nil
}

// Handler serves every request of the HTTP server.
func (a *App) Handler() http.Handler { return a.handler }

// Mode is the mode currently served.
func (a *App) Mode() config.Mode {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.mode
}

// Close stops the application, if any. Shut the HTTP server down first.
func (a *App) Close(ctx context.Context) error {
	a.mu.Lock()
	a.closed = true
	live := a.live
	a.mu.Unlock()
	if live == nil {
		return nil
	}
	return live.Close(ctx)
}

// Prepare implements installer.Activator: it builds the application on the
// context of Boot, not on that of the installing request.
func (a *App) Prepare(_ context.Context, cfg config.Config) (installer.Activation, error) {
	live, err := BuildLive(a.baseCtx, cfg, a.logger) //nolint:contextcheck // see above
	if err != nil {
		return nil, err
	}
	return &activation{app: a, live: live}, nil
}

type activation struct {
	app  *App
	live *Live
}

// Activate swaps the installer for the application: requests that follow,
// /api/v1/install/* included, reach the application.
func (x *activation) Activate() error {
	a := x.app
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return errShuttingDown
	}
	a.live = x.live
	a.mode = config.ModeLive
	a.handler.Swap(x.live.Handler())
	return nil
}

func (x *activation) Abort(ctx context.Context) error {
	return x.live.Close(ctx)
}
