package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
)

// maxErrorBody bounds how much of a failed response is read.
const maxErrorBody = 64 << 10

// apiError is a non-2xx answer of the server.
type apiError struct {
	Status  int
	Code    string
	Message string
}

func (e *apiError) Error() string {
	return fmt.Sprintf("HTTP %d %s: %s", e.Status, e.Code, e.Message)
}

// failureCode describes a failed request for the report, such as
// "409 attempt_closed" or "timeout".
func failureCode(err error) string {
	var apiErr *apiError
	switch {
	case err == nil:
		return ""
	case errors.As(err, &apiErr):
		return strconv.Itoa(apiErr.Status) + " " + apiErr.Code
	case isTimeout(err):
		return "timeout"
	default:
		return "transport"
	}
}

// api calls the REST API of the server under test.
type api struct {
	base   string
	client *http.Client
}

// newAPI keeps up to maxIdle connections open, one for each simulated
// browser, so that a burst reuses them instead of opening new ones.
func newAPI(base string, maxIdle int, timeout time.Duration) *api {
	transport := &http.Transport{
		Proxy:               nil,
		DialContext:         (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		MaxIdleConns:        maxIdle,
		MaxIdleConnsPerHost: maxIdle,
		IdleConnTimeout:     5 * time.Minute,
		ForceAttemptHTTP2:   false,
	}
	return &api{base: base, client: &http.Client{Transport: transport, Timeout: timeout}}
}

func (a *api) close() {
	a.client.CloseIdleConnections()
}

// request is one call of the REST API.
type request struct {
	method, path string
	// token is sent as a Bearer token, cookie as the refresh token cookie.
	token  string
	cookie *http.Cookie
	body   any
	out    any
}

// call sends body as JSON, with a Bearer token if one is given, and decodes a
// 2xx answer into out. A non-2xx answer is an *apiError.
func (a *api) call(ctx context.Context, method, path, token string, body, out any) error {
	_, err := a.send(ctx, request{method: method, path: path, token: token, body: body, out: out})
	return err
}

// send carries out r and returns the cookies the server set.
func (a *api) send(ctx context.Context, r request) (cookies []*http.Cookie, err error) {
	method, path := r.method, r.path
	var reader io.Reader
	if r.body != nil {
		raw, marshalErr := json.Marshal(r.body)
		if marshalErr != nil {
			return nil, fmt.Errorf("encode %s %s: %w", method, path, marshalErr)
		}
		reader = bytes.NewReader(raw)
	}
	// #nosec G704 -- base is the loopback server under test (see loopbackPort)
	req, err := http.NewRequestWithContext(ctx, method, a.base+path, reader)
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", method, path, err)
	}
	req.Header.Set("Accept", "application/json")
	if r.body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if r.token != "" {
		req.Header.Set("Authorization", "Bearer "+r.token)
	}
	if r.cookie != nil {
		req.AddCookie(r.cookie)
	}

	res, err := a.client.Do(req) // #nosec G704 -- see above
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer func() {
		// Read to the end, so that the connection is reused.
		_, drainErr := io.Copy(io.Discard, res.Body)
		err = errors.Join(err, drainErr, res.Body.Close())
	}()

	if res.StatusCode < 200 || res.StatusCode >= 300 {
		failed := &apiError{Status: res.StatusCode}
		var problem generated.ProblemDetail
		raw, readErr := io.ReadAll(io.LimitReader(res.Body, maxErrorBody))
		if readErr == nil && json.Unmarshal(raw, &problem) == nil {
			failed.Code, failed.Message = problem.Code, problem.Message
		}
		return nil, failed
	}
	if r.out != nil {
		if err = json.NewDecoder(res.Body).Decode(r.out); err != nil {
			return nil, fmt.Errorf("decode %s %s: %w", method, path, err)
		}
	}
	return res.Cookies(), nil
}

// timed runs one call and records it in s.
func (a *api) timed(ctx context.Context, s *series, method, path, token string, body, out any) error {
	start := time.Now()
	err := a.call(ctx, method, path, token, body, out)
	s.observe(start, classify(http.StatusOK, err), failureCode(err))
	return err
}
