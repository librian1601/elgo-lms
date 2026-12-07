package system

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
)

type fakeDatabase struct {
	check func(context.Context) error
}

func (f fakeDatabase) HealthCheck(ctx context.Context) (int32, error) { return 1, f.check(ctx) }

type fakeRedis struct {
	check func(context.Context) error
}

func (f fakeRedis) HealthCheck(ctx context.Context) error { return f.check(ctx) }

func TestGetHealth(t *testing.T) {
	t.Parallel()

	healthy := func(context.Context) error { return nil }
	failing := func(context.Context) error { return errors.New("connection refused") }
	hanging := func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	}

	tests := []struct {
		name         string
		database     func(context.Context) error
		redis        func(context.Context) error
		wantCode     int
		wantStatus   generated.HealthStatus
		wantDatabase generated.DependencyStatus
		wantRedis    generated.DependencyStatus
	}{
		{"all up", healthy, healthy, http.StatusOK, generated.Ok, generated.Up, generated.Up},
		{"database down", failing, healthy, http.StatusServiceUnavailable, generated.Degraded, generated.Down, generated.Up},
		{"redis down", healthy, failing, http.StatusServiceUnavailable, generated.Degraded, generated.Up, generated.Down},
		{"both down", failing, failing, http.StatusServiceUnavailable, generated.Degraded, generated.Down, generated.Down},
		{"database hangs", hanging, healthy, http.StatusServiceUnavailable, generated.Degraded, generated.Down, generated.Up},
	}

	// A non-UTC clock proves the handler converts the timestamp.
	local := time.Date(2026, 12, 7, 22, 0, 0, 0, time.FixedZone("WIB", 7*60*60))

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := NewHandler(fakeDatabase{tt.database}, fakeRedis{tt.redis}, slog.New(slog.DiscardHandler))
			h.timeout = 50 * time.Millisecond
			h.now = func() time.Time { return local }

			rec := httptest.NewRecorder()
			response, err := h.GetHealth(t.Context(), generated.GetHealthRequestObject{})
			if err != nil {
				t.Fatalf("GetHealth: %v", err)
			}
			if err := response.VisitGetHealthResponse(rec); err != nil {
				t.Fatalf("write response: %v", err)
			}

			if rec.Code != tt.wantCode {
				t.Errorf("code = %d, want %d", rec.Code, tt.wantCode)
			}
			var body map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode %q: %v", rec.Body, err)
			}
			want := map[string]string{
				"status":    string(tt.wantStatus),
				"database":  string(tt.wantDatabase),
				"redis":     string(tt.wantRedis),
				"timestamp": "2026-12-07T15:00:00Z",
			}
			if len(body) != len(want) {
				t.Errorf("body = %v, want only %v", body, want)
			}
			for key, value := range want {
				if body[key] != value {
					t.Errorf("%s = %q, want %q", key, body[key], value)
				}
			}
		})
	}
}
