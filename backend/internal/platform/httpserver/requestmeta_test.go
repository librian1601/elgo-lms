package httpserver

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRequestMetaReachesHandlers(t *testing.T) {
	t.Parallel()
	router := NewRouter(slog.New(slog.DiscardHandler), "http://localhost:5173")
	var got RequestMeta
	router.Get("/probe", func(_ http.ResponseWriter, r *http.Request) {
		// Work that outlives the request, such as an event handler, still knows it.
		got = RequestMetaFrom(context.WithoutCancel(r.Context()))
	})
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/probe", nil)
	request.RemoteAddr = "192.0.2.7:4711"
	request.Header.Set("User-Agent", "probe/1.0")
	request.Header.Set("X-Request-Id", "request-7")
	request.Header.Set("X-Forwarded-For", "198.51.100.1") // the peer is no trusted proxy
	router.ServeHTTP(httptest.NewRecorder(), request)

	if want := (RequestMeta{ClientIP: "192.0.2.7", UserAgent: "probe/1.0", RequestID: "request-7"}); got != want {
		t.Errorf("RequestMetaFrom = %+v, want %+v", got, want)
	}
	if empty := RequestMetaFrom(t.Context()); empty != (RequestMeta{}) {
		t.Errorf("RequestMetaFrom without a request = %+v", empty)
	}
}
