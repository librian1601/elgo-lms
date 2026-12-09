package main

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/librian1601/elgo-lms/backend/internal/platform/config"
)

func TestParseOptions(t *testing.T) {
	t.Parallel()
	defaults, err := parseOptions(nil, io.Discard)
	if err != nil {
		t.Fatalf("defaults: %v", err)
	}
	if defaults.students != 1000 || defaults.questions != 10 || defaults.wsRatio != 0.5 ||
		defaults.dbName != "elgo_lms_loadtest" || defaults.baseURL != "http://127.0.0.1:18085" {
		t.Errorf("defaults = %+v", defaults)
	}

	invalid := [][]string{
		{"-students=0"},
		{"-questions=101"},
		{"-ws-ratio=1.5"},
		{"-waves=1"},
		{"-timeout=0s"},
		{"-session-history=-1"},
		{"-pool-max-conns=-2"},
		{"-base-url=http://10.0.0.7:18085"},
		{"-unknown-flag"},
	}
	for _, args := range invalid {
		if _, err := parseOptions(args, io.Discard); err == nil {
			t.Errorf("parseOptions(%v) accepted invalid input", args)
		}
	}
}

func TestLoopbackPort(t *testing.T) {
	t.Parallel()
	tests := []struct {
		url     string
		want    int
		wantErr bool
	}{
		{"http://127.0.0.1:18085", 18085, false},
		{"http://localhost:9000/", 9000, false},
		{"http://[::1]:8081", 8081, false},
		{"http://192.168.1.10:18085", 0, true},
		{"https://127.0.0.1:18085", 0, true},
		{"http://127.0.0.1", 0, true},
		{"http://127.0.0.1:18085/api", 0, true},
		{"http://127.0.0.1:70000", 0, true},
	}
	for _, tt := range tests {
		got, err := loopbackPort(tt.url)
		if (err != nil) != tt.wantErr || got != tt.want {
			t.Errorf("loopbackPort(%q) = %d, %v; want %d, error %v", tt.url, got, err, tt.want, tt.wantErr)
		}
	}
}

// TestCheckTarget guards the development and test databases: the load test
// creates and drops its database, so it must refuse every other one.
func TestCheckTarget(t *testing.T) {
	t.Parallel()
	cfg := config.Config{
		DatabaseURL:     "postgres://postgres@127.0.0.1:5432/elgo_lms_dev?sslmode=disable",
		TestDatabaseURL: "postgres://postgres@127.0.0.1:5432/elgo_lms_test?sslmode=disable",
		RedisDB:         0,
	}
	pointsAtLoadtest := cfg
	pointsAtLoadtest.DatabaseURL = "postgres://postgres@127.0.0.1:5432/elgo_lms_loadtest"
	tests := []struct {
		name    string
		db      string
		redisDB int
		cfg     config.Config
		wantErr string
	}{
		{"dedicated database", "elgo_lms_loadtest", 15, cfg, ""},
		{"the development database", "elgo_lms_dev", 15, cfg, "_loadtest"},
		{"the test database", "elgo_lms_test", 15, cfg, "_loadtest"},
		{"not a plain identifier", "x; drop database elgo_lms_dev; --_loadtest", 15, cfg, "_loadtest"},
		{"upper case", "Elgo_loadtest", 15, cfg, "_loadtest"},
		{"DATABASE_URL itself", "elgo_lms_loadtest", 15, pointsAtLoadtest, "DATABASE_URL"},
		{"the development redis database", "elgo_lms_loadtest", 0, cfg, "REDIS_DB"},
		{"no such redis database", "elgo_lms_loadtest", 16, cfg, "between 0 and 15"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := checkTarget(tt.db, tt.redisDB, tt.cfg)
			switch {
			case tt.wantErr == "" && err != nil:
				t.Errorf("unexpected error: %v", err)
			case tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)):
				t.Errorf("error = %v, want one mentioning %q", err, tt.wantErr)
			}
		})
	}
}

func TestServerDatabaseURL(t *testing.T) {
	t.Parallel()
	base := "postgres://postgres@127.0.0.1:5432/elgo_lms_loadtest?sslmode=disable"
	if got, err := serverDatabaseURL(base, 0); err != nil || got != base {
		t.Errorf("pool 0 = %q, %v; want the URL unchanged", got, err)
	}
	got, err := serverDatabaseURL(base, 24)
	if err != nil || !strings.Contains(got, "pool_max_conns=24") || !strings.Contains(got, "sslmode=disable") {
		t.Errorf("pool 24 = %q, %v", got, err)
	}
}

func TestForEach(t *testing.T) {
	t.Parallel()
	t.Run("runs every index within the limit", func(t *testing.T) {
		t.Parallel()
		var ran, running, peak atomic.Int64
		err := forEach(t.Context(), 50, 4, func(context.Context, int) error {
			now := running.Add(1)
			for {
				old := peak.Load()
				if now <= old || peak.CompareAndSwap(old, now) {
					break
				}
			}
			time.Sleep(time.Millisecond)
			running.Add(-1)
			ran.Add(1)
			return nil
		})
		if err != nil || ran.Load() != 50 || peak.Load() > 4 {
			t.Errorf("err = %v, ran = %d, peak concurrency = %d", err, ran.Load(), peak.Load())
		}
	})
	t.Run("stops after the first error", func(t *testing.T) {
		t.Parallel()
		boom := errors.New("boom")
		var ran atomic.Int64
		err := forEach(t.Context(), 1000, 2, func(_ context.Context, i int) error {
			ran.Add(1)
			if i == 3 {
				return boom
			}
			time.Sleep(time.Millisecond)
			return nil
		})
		if !errors.Is(err, boom) || ran.Load() >= 1000 {
			t.Errorf("err = %v after %d calls, want boom and an early stop", err, ran.Load())
		}
	})
}
