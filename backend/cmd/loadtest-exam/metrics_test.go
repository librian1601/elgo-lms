package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"testing"
	"time"
)

func TestPercentile(t *testing.T) {
	t.Parallel()
	hundred := make([]time.Duration, 100)
	for i := range hundred {
		hundred[i] = time.Duration(i+1) * time.Millisecond
	}
	tests := []struct {
		name   string
		sorted []time.Duration
		p      float64
		want   time.Duration
	}{
		{"p50 of 1..100", hundred, 50, 50 * time.Millisecond},
		{"p95 of 1..100", hundred, 95, 95 * time.Millisecond},
		{"p99 of 1..100", hundred, 99, 99 * time.Millisecond},
		{"p100 is the max", hundred, 100, 100 * time.Millisecond},
		{"one sample", hundred[:1], 99, time.Millisecond},
		{"nearest rank rounds up", hundred[:3], 50, 2 * time.Millisecond},
		{"no samples", nil, 50, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := percentile(tt.sorted, tt.p); got != tt.want {
				t.Errorf("percentile = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestClassify(t *testing.T) {
	t.Parallel()
	conflict := &apiError{Status: 409, Code: "attempt_closed"}
	tests := []struct {
		name     string
		err      error
		want     outcome
		wantCode string
	}{
		{"success", nil, outcomeOK, ""},
		{"conflict", conflict, outcomeClient, "409 attempt_closed"},
		{"wrapped and joined conflict", errors.Join(fmt.Errorf("start: %w", conflict), nil), outcomeClient, "409 attempt_closed"},
		{"server error", &apiError{Status: 503, Code: "unavailable"}, outcomeServer, "503 unavailable"},
		{"deadline", fmt.Errorf("await ack: %w", context.DeadlineExceeded), outcomeTimeout, "timeout"},
		{"broken connection", io.ErrUnexpectedEOF, outcomeTransport, "transport"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := classify(200, tt.err); got != tt.want {
				t.Errorf("classify = %d, want %d", got, tt.want)
			}
			if got := failureCode(tt.err); got != tt.wantCode {
				t.Errorf("failureCode = %q, want %q", got, tt.wantCode)
			}
		})
	}
}

func TestWSOutcome(t *testing.T) {
	t.Parallel()
	tests := []struct {
		err  error
		want outcome
	}{
		{nil, outcomeOK},
		{&socketError{Code: "internal"}, outcomeServer},
		{&socketError{Code: "attempt_closed"}, outcomeClient},
		{context.DeadlineExceeded, outcomeTimeout},
		{errSocketClosed, outcomeTransport},
	}
	for _, tt := range tests {
		if got, _ := wsOutcome(tt.err); got != tt.want {
			t.Errorf("wsOutcome(%v) = %d, want %d", tt.err, got, tt.want)
		}
	}
}

func TestSeriesSummarize(t *testing.T) {
	t.Parallel()
	s := newSeries()
	start := time.Now()
	s.observe(start, outcomeOK, "")
	s.observe(start, outcomeOK, "ignored for successes")
	s.observe(start, outcomeServer, "500 internal")
	s.observe(start, outcomeTimeout, "timeout")
	got := s.summarize("submit")
	if got.Requests != 4 || got.OK != 2 || got.Server != 1 || got.Timeout != 1 || got.failures() != 2 {
		t.Errorf("summary = %+v", got)
	}
	if len(got.Codes) != 2 || got.Codes["500 internal"] != 1 || got.Codes["timeout"] != 1 {
		t.Errorf("codes = %v", got.Codes)
	}
	if got.Min > got.P50 || got.P50 > got.Max || got.Wall < got.Max {
		t.Errorf("inconsistent latencies %+v", got)
	}
}
