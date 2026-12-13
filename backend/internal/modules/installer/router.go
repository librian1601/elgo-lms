package installer

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"time"

	"github.com/go-chi/chi/v5/middleware"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/api/generated/installapi"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/httpserver"
)

const (
	healthPath   = "/api/v1/health"
	statusPath   = "/api/v1/install/status"
	completePath = "/api/v1/install/complete"

	maxBodyBytes     = 1 << 20
	maxCompleteBytes = maxLogoBytes + maxBodyBytes
	// completeDeadline replaces the server's timeouts for an installation,
	// which migrates the database and starts the application.
	completeDeadline = installTimeout + 30*time.Second
)

// RouterOptions configure NewRouter.
type RouterOptions struct {
	Service        *Service
	Token          Token
	Limiter        *FailureLimiter
	FrontendOrigin string
	TrustedProxies []netip.Prefix
	Logger         *slog.Logger
}

// NewRouter serves Setup Mode: the installer API, a health check that reports
// setup_required, and 503 setup_required for every other API route, so that
// the SPA knows to open /install.
func NewRouter(opts RouterOptions) http.Handler {
	logger := opts.Logger
	r := httpserver.NewRouter(logger, opts.FrontendOrigin, opts.TrustedProxies...)
	r.Get(healthPath, health(logger))

	strict := installapi.NewStrictHandlerWithOptions(NewHandler(opts.Service), nil, installapi.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  httpserver.RequestErrorHandler(logger),
		ResponseErrorHandlerFunc: responseErrorHandler(logger),
	})
	installapi.HandlerWithOptions(strict, installapi.ChiServerOptions{
		BaseRouter:       r,
		ErrorHandlerFunc: httpserver.RequestErrorHandler(logger),
		// The last middleware runs first.
		Middlewares: []installapi.MiddlewareFunc{
			noStoreHeaders,
			requireToken(opts.Token, opts.Limiter, opts.TrustedProxies, logger),
			limitBody(logger),
		},
	})

	r.Handle("/api/v1/install/*", httpserver.NotFound(logger))
	setupRequired := httpserver.NewProblem(http.StatusServiceUnavailable, "setup_required", "Application is not installed yet", nil)
	r.Handle("/api/v1/*", http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		httpserver.WriteProblem(logger, w, req, setupRequired)
	}))
	return r
}

// noStoreHeaders keeps installer responses (including one-time deployment
// artifacts containing generated secrets) out of browser and proxy caches.
func noStoreHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Pragma", "no-cache")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

// requireToken checks X-Setup-Token on every installer route but the status,
// and locks out clients that guess.
func requireToken(token Token, limiter *FailureLimiter, trustedProxies []netip.Prefix, logger *slog.Logger) installapi.MiddlewareFunc {
	invalidToken := httpserver.NewProblem(http.StatusUnauthorized, "invalid_setup_token",
		"the setup token is missing or wrong", nil)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == statusPath {
				next.ServeHTTP(w, r)
				return
			}
			client := httpserver.ClientIP(r, trustedProxies)
			if wait, blocked := limiter.Blocked(client); blocked {
				httpserver.WriteProblem(logger, w, r, httpserver.ProblemFor(apperr.RateLimited(wait)))
				return
			}
			if !token.Verify(r.Header.Get(TokenHeader)) {
				limiter.Fail(client)
				logger.WarnContext(r.Context(), "installer: wrong setup token",
					slog.String("request_id", middleware.GetReqID(r.Context())), slog.String("client", client))
				httpserver.WriteProblem(logger, w, r, invalidToken)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// limitBody bounds request bodies and gives an installation the time it needs.
func limitBody(logger *slog.Logger) installapi.MiddlewareFunc {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			limit := int64(maxBodyBytes)
			if r.URL.Path == completePath {
				limit = maxCompleteBytes
				controller := http.NewResponseController(w)
				deadline := time.Now().Add(completeDeadline)
				err := errors.Join(controller.SetReadDeadline(deadline), controller.SetWriteDeadline(deadline))
				// Test recorders have no connection to set deadlines on.
				if err != nil && !errors.Is(err, http.ErrNotSupported) {
					logger.WarnContext(r.Context(), "installer: extend deadlines", slog.Any("error", err))
				}
			}
			r.Body = http.MaxBytesReader(w, r.Body, limit)
			next.ServeHTTP(w, r)
		})
	}
}

// responseErrorHandler reports failed connections with their safe reasons and
// leaves every other error to the shared mapping.
func responseErrorHandler(logger *slog.Logger) func(http.ResponseWriter, *http.Request, error) {
	fallback := httpserver.ResponseErrorHandler(logger)
	return func(w http.ResponseWriter, r *http.Request, err error) {
		if connErr, ok := isConnectionError(err); ok {
			httpserver.WriteProblem(logger, w, r, httpserver.NewProblem(http.StatusUnprocessableEntity,
				"connection_failed", "a connection could not be used", connErr.Details))
			return
		}
		fallback(w, r, err)
	}
}

// health answers like GET /api/v1/health of Live Mode, without dependencies.
func health(logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		err := json.NewEncoder(w).Encode(generated.HealthResponse{
			Status:    generated.SetupRequired,
			Database:  generated.Unconfigured,
			Redis:     generated.Unconfigured,
			Timestamp: time.Now().UTC(),
		})
		if err != nil {
			logger.WarnContext(r.Context(), "installer: write health", slog.Any("error", err))
		}
	}
}
