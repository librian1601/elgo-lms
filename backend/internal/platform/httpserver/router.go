// Package httpserver provides the shared chi router, middleware and error responses.
package httpserver

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
)

const (
	corsMaxAgeSeconds = 300

	// PackagePathPrefix is where interactive content packages are served, as
	// /pkg/{token}/{path}. The token is a credential, so the access log leaves
	// it out.
	PackagePathPrefix = "/pkg/"
)

// exposedHeaders are the response headers, beyond the CORS-safelisted ones,
// that the SPA reads when it is served from another origin than the API: the
// question bank export reports how many questions its format left out, which
// tells the page why an Aiken file came out empty.
var exposedHeaders = []string{
	"ETag", middleware.RequestIDHeader, "X-Export-Exported-Count", "X-Export-Skipped-Count",
}

// NewRouter returns a router with request IDs, trusted-proxy-aware access
// logging, panic recovery and CORS for frontendOrigin.
func NewRouter(logger *slog.Logger, frontendOrigin string, trustedProxies ...netip.Prefix) *chi.Mux {
	trusted := slices.Clone(trustedProxies)
	r := chi.NewRouter()
	r.Use(
		middleware.RequestID,
		requestLogger(logger, trusted),
		recoverer(logger),
		cors.Handler(cors.Options{
			AllowedOrigins: []string{frontendOrigin},
			AllowedMethods: []string{
				http.MethodGet, http.MethodPost, http.MethodPut,
				http.MethodPatch, http.MethodDelete, http.MethodOptions,
			},
			// X-Setup-Token authenticates the web installer of Setup Mode.
			AllowedHeaders: []string{
				"Accept", "Authorization", "Content-Type", "If-None-Match", "X-Setup-Token", middleware.RequestIDHeader,
			},
			ExposedHeaders: exposedHeaders,
			// Lets the SPA send the refresh cookie. Safe only because the
			// origin is a single explicit value, never a wildcard.
			AllowCredentials: true,
			MaxAge:           corsMaxAgeSeconds,
		}),
	)
	r.NotFound(NotFound(logger))
	return r
}

type logFieldsKey struct{}

// logFields collects values that inner middleware learns about a request, for
// the access log written by the outermost one.
type logFields struct{ userID string }

// SetLogUserID adds the authenticated user to the log lines of this request.
func SetLogUserID(ctx context.Context, userID string) {
	if fields, ok := ctx.Value(logFieldsKey{}).(*logFields); ok {
		fields.userID = userID
	}
}

func logUserID(ctx context.Context) string {
	if fields, ok := ctx.Value(logFieldsKey{}).(*logFields); ok {
		return fields.userID
	}
	return ""
}

// loggedPath returns the path of a request without the launch token of a
// content package.
func loggedPath(path string) string {
	rest, found := strings.CutPrefix(path, PackagePathPrefix)
	if !found {
		return path
	}
	_, file, _ := strings.Cut(rest, "/")
	return PackagePathPrefix + "[token]/" + file
}

// requestLogger writes one structured line per request and echoes the request ID.
// It logs the path only: query strings may carry tokens.
func requestLogger(logger *slog.Logger, trustedProxies []netip.Prefix) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			requestID := middleware.GetReqID(r.Context())
			clientIP := ClientIP(r, trustedProxies)
			w.Header().Set(middleware.RequestIDHeader, requestID)
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			fields := &logFields{}
			ctx := WithClientIP(context.WithValue(r.Context(), logFieldsKey{}, fields), clientIP)
			ctx = WithRequestMeta(ctx, RequestMeta{ClientIP: clientIP, UserAgent: r.UserAgent(), RequestID: requestID})

			defer func() { //nolint:contextcheck // false positive: the context comes from r
				status := ww.Status()
				if status == 0 {
					status = http.StatusOK
				}
				level := slog.LevelInfo
				if status >= http.StatusInternalServerError {
					level = slog.LevelError
				}
				attrs := []slog.Attr{
					slog.String("request_id", requestID),
					slog.String("client_ip", clientIP),
					slog.String("method", r.Method),
					slog.String("path", loggedPath(r.URL.Path)),
					slog.Int("status", status),
					slog.Int("bytes", ww.BytesWritten()),
					slog.Duration("duration", time.Since(start)),
				}
				if fields.userID != "" {
					attrs = append(attrs, slog.String("user_id", fields.userID))
				}
				logger.LogAttrs(r.Context(), level, "http request", attrs...)
			}()

			next.ServeHTTP(ww, r.WithContext(ctx))
		})
	}
}

// recoverer turns a panic into a logged 500 Problem response.
func recoverer(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() { //nolint:contextcheck // false positive: the context comes from r
				rec := recover()
				if rec == nil {
					return
				}
				// net/http uses this sentinel to abort a response on purpose.
				if err, ok := rec.(error); ok && errors.Is(err, http.ErrAbortHandler) {
					panic(rec)
				}
				logger.ErrorContext(r.Context(), "panic recovered",
					slog.String("request_id", middleware.GetReqID(r.Context())),
					slog.Any("panic", rec),
					slog.String("stack", string(debug.Stack())),
				)
				// A response that already started cannot be replaced.
				if ww, ok := w.(middleware.WrapResponseWriter); ok && ww.Status() != 0 {
					return
				}
				writeProblem(logger, w, r, internalProblem)
			}()

			next.ServeHTTP(w, r)
		})
	}
}
