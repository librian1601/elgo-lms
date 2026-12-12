package httpserver

import (
	"net/http"
	"sync"
)

// SwitchableHandler serves every request with the handler installed last, so
// that the server can move from the web installer to the application without
// a restart. A request keeps the handler it started with.
type SwitchableHandler struct {
	mu      sync.RWMutex
	handler http.Handler
}

// NewSwitchableHandler starts with initial.
func NewSwitchableHandler(initial http.Handler) *SwitchableHandler {
	return &SwitchableHandler{handler: initial}
}

// ServeHTTP passes the request to the current handler. The lock is not held
// while it runs, so a request may itself swap the handler.
func (s *SwitchableHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	handler := s.handler
	s.mu.RUnlock()
	handler.ServeHTTP(w, r)
}

// Swap installs next for the requests that follow and returns the previous
// handler.
func (s *SwitchableHandler) Swap(next http.Handler) http.Handler {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := s.handler
	s.handler = next
	return previous
}
