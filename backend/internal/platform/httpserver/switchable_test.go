package httpserver

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func text(body string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if _, err := io.WriteString(w, body); err != nil {
			panic(err)
		}
	})
}

func get(t *testing.T, h http.Handler) string {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
	return rec.Body.String()
}

func TestSwitchableHandlerSwaps(t *testing.T) {
	t.Parallel()

	setup, live := text("setup"), text("live")
	h := NewSwitchableHandler(setup)
	if got := get(t, h); got != "setup" {
		t.Fatalf("before swap = %q", got)
	}
	if previous := h.Swap(live); previous == nil {
		t.Error("Swap returned no previous handler")
	}
	if got := get(t, h); got != "live" {
		t.Errorf("after swap = %q", got)
	}
}

// A request may swap the handler while it is being served, as the installer
// does when it finishes.
func TestSwitchableHandlerSwapFromRequest(t *testing.T) {
	t.Parallel()

	h := NewSwitchableHandler(nil)
	h.Swap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		h.Swap(text("live"))
		w.WriteHeader(http.StatusOK)
	}))
	get(t, h)
	if got := get(t, h); got != "live" {
		t.Errorf("after an in-request swap = %q", got)
	}
}

func TestSwitchableHandlerConcurrent(t *testing.T) {
	t.Parallel()

	h := NewSwitchableHandler(text("a"))
	var wg sync.WaitGroup
	for i := range 50 {
		wg.Go(func() {
			if i%10 == 0 {
				h.Swap(text("b"))
				return
			}
			if got := get(t, h); got != "a" && got != "b" {
				t.Errorf("served %q", got)
			}
		})
	}
	wg.Wait()
}
