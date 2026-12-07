// Package api composes the module handlers into the single strict server that
// oapi-codegen generates, and mounts it with authentication.
package api

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/iam"
	"github.com/librian1601/elgo-lms/backend/internal/modules/system"
	"github.com/librian1601/elgo-lms/backend/internal/platform/httpserver"
)

const maxBodyBytes = 1 << 20

// publicRoutes are the operations without `security` in api/openapi.yaml. Every
// other route requires a Bearer token, so new endpoints are protected by default.
var publicRoutes = map[string]bool{
	"GET /api/v1/health":        true,
	"POST /api/v1/auth/login":   true,
	"POST /api/v1/auth/refresh": true,
	"POST /api/v1/auth/logout":  true,
}

// The aliases give the embedded handlers distinct field names.
type (
	systemHandler = system.Handler
	iamHandler    = iam.Handler
)

// Server delegates each operation to the module that owns it.
type Server struct {
	*systemHandler
	*iamHandler
}

var _ generated.StrictServerInterface = (*Server)(nil)

// NewServer composes the module handlers.
func NewServer(systemModule *system.Handler, iamModule *iam.Handler) *Server {
	return &Server{systemHandler: systemModule, iamHandler: iamModule}
}

// Mount registers all API routes on router.
func Mount(router chi.Router, server *Server, authenticator iam.Authenticator, logger *slog.Logger) {
	strict := generated.NewStrictHandlerWithOptions(server, nil, generated.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  httpserver.RequestErrorHandler(logger),
		ResponseErrorHandlerFunc: httpserver.ResponseErrorHandler(logger),
	})
	generated.HandlerWithOptions(strict, generated.ChiServerOptions{
		BaseRouter:       router,
		ErrorHandlerFunc: httpserver.RequestErrorHandler(logger),
		Middlewares: []generated.MiddlewareFunc{
			iam.Authenticate(authenticator, isPublic, httpserver.ResponseErrorHandler(logger)),
			limitBody,
		},
	})
}

func isPublic(r *http.Request) bool {
	return publicRoutes[r.Method+" "+chi.RouteContext(r.Context()).RoutePattern()]
}

func limitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		next.ServeHTTP(w, r)
	})
}
