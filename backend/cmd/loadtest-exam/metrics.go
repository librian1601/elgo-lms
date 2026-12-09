package main

import (
	"context"
	"errors"
	"maps"
	"net"
	"slices"
	"sync"
	"time"
)

// outcome classifies one request or WebSocket exchange.
type outcome int

const (
	outcomeOK outcome = iota
	// outcomeClient is a 4xx, or a WebSocket error frame other than "internal".
	outcomeClient
	// outcomeServer is a 5xx, or a WebSocket error frame "internal".
	outcomeServer
	outcomeTimeout
	// outcomeTransport is a failed connection, a dropped socket or a body that
	// could not be read.
	outcomeTransport
	outcomeCount
)

// classify maps a status code and transport error to an outcome.
func classify(status int, err error) outcome {
	var apiErr *apiError
	switch {
	case errors.As(err, &apiErr):
		status = apiErr.Status
	case err != nil:
		if isTimeout(err) {
			return outcomeTimeout
		}
		return outcomeTransport
	}
	switch {
	case status >= 200 && status < 300:
		return outcomeOK
	case status >= 500:
		return outcomeServer
	default:
		return outcomeClient
	}
}

func isTimeout(err error) bool {
	var netErr net.Error
	return errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout())
}

// series collects the latencies and outcomes of one kind of request.
type series struct {
	mu        sync.Mutex
	durations []time.Duration
	outcomes  [outcomeCount]int
	// codes counts failures by status and problem code, such as "409 attempt_closed".
	codes map[string]int
	first time.Time
	last  time.Time
}

func newSeries() *series {
	return &series{codes: map[string]int{}}
}

// observe records one request that started at start and ended now. code
// describes a failure and is ignored for successes.
func (s *series) observe(start time.Time, result outcome, code string) {
	end := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.durations = append(s.durations, end.Sub(start))
	s.outcomes[result]++
	if result != outcomeOK && code != "" {
		s.codes[code]++
	}
	if s.first.IsZero() || start.Before(s.first) {
		s.first = start
	}
	if end.After(s.last) {
		s.last = end
	}
}

// summary is the report line of a series.
type summary struct {
	Name      string         `json:"name"`
	Requests  int            `json:"requests"`
	OK        int            `json:"ok_2xx"`
	Client    int            `json:"client_4xx"`
	Server    int            `json:"server_5xx"`
	Timeout   int            `json:"timeouts"`
	Transport int            `json:"transport_errors"`
	Min       time.Duration  `json:"min_ns"`
	P50       time.Duration  `json:"p50_ns"`
	P95       time.Duration  `json:"p95_ns"`
	P99       time.Duration  `json:"p99_ns"`
	Max       time.Duration  `json:"max_ns"`
	Wall      time.Duration  `json:"wall_ns"`
	RPS       float64        `json:"requests_per_second"`
	Codes     map[string]int `json:"failure_codes,omitempty"`
}

// failures counts everything but successes.
func (s summary) failures() int {
	return s.Requests - s.OK
}

func (s *series) summarize(name string) summary {
	s.mu.Lock()
	defer s.mu.Unlock()
	sorted := slices.Clone(s.durations)
	slices.Sort(sorted)
	out := summary{
		Name: name, Requests: len(sorted),
		OK: s.outcomes[outcomeOK], Client: s.outcomes[outcomeClient], Server: s.outcomes[outcomeServer],
		Timeout: s.outcomes[outcomeTimeout], Transport: s.outcomes[outcomeTransport],
		Codes: maps.Clone(s.codes),
	}
	if len(sorted) == 0 {
		return out
	}
	out.Min, out.Max = sorted[0], sorted[len(sorted)-1]
	out.P50, out.P95, out.P99 = percentile(sorted, 50), percentile(sorted, 95), percentile(sorted, 99)
	out.Wall = s.last.Sub(s.first)
	if out.Wall > 0 {
		out.RPS = float64(len(sorted)) / out.Wall.Seconds()
	}
	return out
}

// percentile returns the nearest-rank p-th percentile of sorted durations.
func percentile(sorted []time.Duration, p float64) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	rank := int(p / 100 * float64(len(sorted)))
	if float64(rank) < p/100*float64(len(sorted)) {
		rank++
	}
	return sorted[min(max(rank, 1), len(sorted))-1]
}
