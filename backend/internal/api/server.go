// Package api composes the module handlers into the single strict server that
// oapi-codegen generates, and mounts it with authentication.
package api

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/course"
	"github.com/librian1601/elgo-lms/backend/internal/modules/iam"
	"github.com/librian1601/elgo-lms/backend/internal/modules/system"
	"github.com/librian1601/elgo-lms/backend/internal/platform/httpserver"
)

const maxBodyBytes = 1 << 20

// routeAccess lists the operations of api/openapi.yaml that anonymous callers may
// use: public ones have no `security`, optional ones also allow the empty
// requirement. Every other route requires a Bearer token, so new endpoints are
// protected by default.
var routeAccess = map[string]iam.Access{
	"GET /api/v1/health":        iam.AccessPublic,
	"POST /api/v1/auth/login":   iam.AccessPublic,
	"POST /api/v1/auth/refresh": iam.AccessPublic,
	"POST /api/v1/auth/logout":  iam.AccessPublic,
	"GET /api/v1/categories":    iam.AccessOptional,
	"GET /api/v1/courses":       iam.AccessOptional,
	"GET /api/v1/courses/{id}":  iam.AccessOptional,
}

// The aliases give the embedded handlers distinct field names.
type (
	systemHandler = system.Handler
	iamHandler    = iam.Handler
	courseHandler = course.Handler
)

// Server delegates each operation to the module that owns it.
type Server struct {
	*systemHandler
	*iamHandler
	*courseHandler
}

var _ generated.StrictServerInterface = (*Server)(nil)

// NewServer composes the module handlers.
func NewServer(systemModule *system.Handler, iamModule *iam.Handler, courseModule *course.Handler) *Server {
	return &Server{systemHandler: systemModule, iamHandler: iamModule, courseHandler: courseModule}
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
			iam.Authenticate(authenticator, accessOf, httpserver.ResponseErrorHandler(logger)),
			limitBody,
		},
	})
}

func accessOf(r *http.Request) iam.Access {
	return routeAccess[r.Method+" "+chi.RouteContext(r.Context()).RoutePattern()]
}

func limitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		next.ServeHTTP(w, r)
	})
}
