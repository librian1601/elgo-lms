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
	"strconv"
	"sync"
	"time"

	"github.com/librian1601/elgo-lms/backend/internal/modules/installer"
	"github.com/librian1601/elgo-lms/backend/internal/modules/system"
	"github.com/librian1601/elgo-lms/backend/internal/platform/config"
	"github.com/librian1601/elgo-lms/backend/internal/platform/httpserver"
	"github.com/librian1601/elgo-lms/backend/internal/webui"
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
	// UI serves the web interface next to the API in both modes. Nil means
	// webui.Handler(), which is nil too unless the binary embeds the
	// interface (make build-release).
	UI http.Handler
	// Build metadata reported by /api/v1/admin/cluster and /metrics.
	Version string
	Commit  string
	// Optional cluster heartbeat overrides (primarily for isolated multi-node tests).
	ClusterKeyPrefix  string
	HeartbeatInterval time.Duration
	HeartbeatTTL      time.Duration
}

// App serves either the application (Live Mode) or the web installer (Setup
// Mode), and moves from the installer to the application when an
// installation completes.
type App struct {
	handler *httpserver.SwitchableHandler
	root    http.Handler
	probes  *system.Probes
	metrics *system.Metrics
	opts    Options
	// ui is the web interface, or nil; see Options.UI.
	ui     http.Handler
	logger *slog.Logger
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
	ui := opts.UI
	if ui == nil {
		embedded, err := webui.Handler()
		if err != nil {
			return nil, err
		}
		ui = embedded
	}
	probes := system.NewProbes(string(opts.Env.Mode()), "", opts.Logger)
	var metrics *system.Metrics
	if opts.Server.MetricsEnabled {
		metrics = system.NewMetrics(system.MetricsOptions{
			Version: opts.Version,
			Commit:  opts.Commit,
			Token:   opts.Server.MetricsToken,
		})
	}
	a := &App{
		ui: ui, logger: opts.Logger, baseCtx: ctx, mode: opts.Env.Mode(),
		probes: probes, metrics: metrics, opts: opts,
	}
	if a.mode == config.ModeLive {
		cfg, err := opts.Env.Config()
		if err != nil {
			return nil, err
		}
		live, err := BuildLiveWithOptions(ctx, cfg, a.logger, a.liveOptions(opts.Env.HasConfigFile()))
		if err != nil {
			return nil, err
		}
		a.live = live
		a.handler = httpserver.NewSwitchableHandler(webui.Wrap(live.Handler(), a.ui))
		a.root = a.wrapOperational(a.handler)
		return a, nil
	}

	setup, err := a.setupHandler(opts)
	if err != nil {
		return nil, err
	}
	a.handler = httpserver.NewSwitchableHandler(webui.Wrap(setup, a.ui))
	a.root = a.wrapOperational(a.handler)
	return a, nil
}

func (a *App) liveOptions(hasConfigFile bool) LiveOptions {
	return LiveOptions{
		Version:           a.opts.Version,
		Commit:            a.opts.Commit,
		HasConfigFile:     hasConfigFile,
		Probes:            a.probes,
		Metrics:           a.metrics,
		ClusterKeyPrefix:  a.opts.ClusterKeyPrefix,
		HeartbeatInterval: a.opts.HeartbeatInterval,
		HeartbeatTTL:      a.opts.HeartbeatTTL,
	}
}

func (a *App) wrapOperational(next http.Handler) http.Handler {
	inner := next
	if a.metrics != nil {
		inner = a.metrics.Middleware(next)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case system.HealthzPath:
			a.probes.ServeHealthz(w, r)
			return
		case system.ReadyzPath:
			a.probes.ServeReadyz(w, r)
			return
		case system.MetricsPath:
			if a.metrics != nil {
				a.metrics.ServeHTTP(w, r)
				return
			}
		}
		inner.ServeHTTP(w, r)
	})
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
		FrontendOrigin: opts.Server.FrontendOrigin, TrustedProxies: opts.Server.TrustedProxies, Logger: a.logger,
	})

	installURL := opts.Server.FrontendOrigin + "/install"
	if a.ui != nil && !opts.Env.EnvSet("FRONTEND_ORIGIN") {
		// This server serves the installer itself, whatever the default
		// FRONTEND_ORIGIN of development says.
		installURL = "http://localhost:" + strconv.Itoa(opts.Server.AppPort) + "/install"
	}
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

// Handler serves every request of the HTTP server, including /healthz, /readyz,
// and optional /metrics.
func (a *App) Handler() http.Handler { return a.root }

// Probes returns the shared liveness/readiness probe controller.
func (a *App) Probes() *system.Probes { return a.probes }

// NodeID returns the live instance's cluster node ID, or empty in Setup Mode.
func (a *App) NodeID() string {
	a.mu.Lock()
	live := a.live
	a.mu.Unlock()
	if live == nil {
		return ""
	}
	return live.NodeID()
}

// StartDraining flips /readyz immediately to 503 and updates the Redis cluster
// heartbeat to draining so load balancers stop routing traffic here.
func (a *App) StartDraining(ctx context.Context) {
	a.probes.MarkDraining()
	a.mu.Lock()
	live := a.live
	a.mu.Unlock()
	if live != nil {
		live.StartDraining(ctx)
	}
}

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
	live, err := BuildLiveWithOptions(a.baseCtx, cfg, a.logger, a.liveOptions(true)) //nolint:contextcheck // see above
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
	a.handler.Swap(webui.Wrap(x.live.Handler(), a.ui))
	return nil
}

func (x *activation) Abort(ctx context.Context) error {
	return x.live.Close(ctx)
}
