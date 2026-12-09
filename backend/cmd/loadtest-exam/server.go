package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/librian1601/elgo-lms/backend/internal/platform/config"
)

const (
	healthTimeout = 30 * time.Second
	stopTimeout   = 30 * time.Second
	// accessTTL outlives any run, so no token expires halfway.
	accessTTL = "2h"
)

// serverProcess is the elgo-lms server under test.
type serverProcess struct {
	cmd     *exec.Cmd
	logPath string
	done    chan struct{}
	waitErr error
	stopped bool
}

// buildServer compiles cmd/server into dir, as a deployment would run it.
func buildServer(ctx context.Context, dir string) (string, error) {
	binary := filepath.Join(dir, "elgo-server")
	cmd := exec.CommandContext(ctx, "go", "build", "-o", binary, "./cmd/server") // #nosec G204 -- fixed arguments
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("go build ./cmd/server: %w\n%s", err, output)
	}
	return binary, nil
}

func randomSecret() (string, error) {
	buf := make([]byte, 48)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("random secret: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// serverDatabaseURL is the load test database URL, with the pool size the run
// asks for; pgxpool reads pool_max_conns from the URL.
func serverDatabaseURL(rawURL string, poolMaxConns int) (string, error) {
	if poolMaxConns <= 0 {
		return rawURL, nil
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("parse database url: %w", err)
	}
	query := parsed.Query()
	query.Set("pool_max_conns", strconv.Itoa(poolMaxConns))
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}

// serverSpec is how the server under test is run.
type serverSpec struct {
	binary  string
	workDir string
	port    int
	env     []string
}

// newServerSpec configures the server for workDir, which holds no .env file:
// the whole configuration is passed in the environment, so nothing of the
// development setup leaks in.
func newServerSpec(binary, workDir string, port int, cfg config.Config, env *environment, opts options, jwtSecret string) (serverSpec, error) {
	databaseURL, err := serverDatabaseURL(env.URL, opts.poolMaxConns)
	if err != nil {
		return serverSpec{}, err
	}
	return serverSpec{binary: binary, workDir: workDir, port: port, env: []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + os.Getenv("HOME"),
		"TMPDIR=" + os.TempDir(),
		"APP_ENV=" + config.EnvProduction,
		"APP_PORT=" + strconv.Itoa(port),
		"FRONTEND_ORIGIN=" + cfg.FrontendOrigin,
		"DATABASE_URL=" + databaseURL,
		"REDIS_ADDR=" + cfg.RedisAddr,
		"REDIS_PASSWORD=" + cfg.RedisPassword,
		"REDIS_DB=" + strconv.Itoa(env.redisDB),
		"JWT_SECRET=" + jwtSecret,
		"JWT_ACCESS_TTL=" + accessTTL,
		"JWT_REFRESH_TTL=" + accessTTL,
		"STORAGE_DRIVER=local",
		"STORAGE_LOCAL_DIR=" + filepath.Join(workDir, "uploads"),
	}}, nil
}

// startServer runs the server, logging to logName in the work directory, and
// waits until it reports itself healthy.
func startServer(ctx context.Context, spec serverSpec, logName string) (*serverProcess, error) {
	logPath := filepath.Join(spec.workDir, logName)
	logFile, err := os.Create(filepath.Clean(logPath))
	if err != nil {
		return nil, fmt.Errorf("create server log: %w", err)
	}

	// stop ends the server with SIGTERM, so the context never kills it.
	cmd := exec.CommandContext(context.WithoutCancel(ctx), spec.binary) // #nosec G204 G702 -- the binary this tool just built
	cmd.Dir = spec.workDir
	cmd.Stdout, cmd.Stderr = logFile, logFile
	cmd.Env = spec.env
	if err = cmd.Start(); err != nil {
		return nil, errors.Join(fmt.Errorf("start server: %w", err), logFile.Close())
	}
	server := &serverProcess{cmd: cmd, logPath: logPath, done: make(chan struct{})}
	go func() {
		server.waitErr = cmd.Wait()
		if closeErr := logFile.Close(); closeErr != nil && server.waitErr == nil {
			server.waitErr = closeErr
		}
		close(server.done)
	}()

	if err = server.awaitHealthy(ctx, fmt.Sprintf("http://127.0.0.1:%d/api/v1/health", spec.port)); err != nil {
		stopErr := server.stop()
		return nil, errors.Join(err, stopErr, fmt.Errorf("server log:\n%s", server.tail(20)))
	}
	return server, nil
}

func (s *serverProcess) pid() int {
	return s.cmd.Process.Pid
}

// awaitHealthy polls the health endpoint until both dependencies are up.
func (s *serverProcess) awaitHealthy(ctx context.Context, healthURL string) error {
	ctx, cancel := context.WithTimeout(ctx, healthTimeout)
	defer cancel()
	client := &http.Client{Timeout: 2 * time.Second}
	for {
		select {
		case <-s.done:
			return fmt.Errorf("server exited during startup: %w", s.waitErr)
		case <-ctx.Done():
			return fmt.Errorf("server not healthy after %s: %w", healthTimeout, ctx.Err())
		case <-time.After(100 * time.Millisecond):
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, healthURL, nil)
		if err != nil {
			return fmt.Errorf("health request: %w", err)
		}
		res, err := client.Do(req)
		if err != nil {
			continue
		}
		if closeErr := res.Body.Close(); closeErr != nil {
			return fmt.Errorf("health response: %w", closeErr)
		}
		if res.StatusCode == http.StatusOK {
			return nil
		}
	}
}

// stop shuts the server down gracefully with SIGTERM, as a deployment would,
// and kills it if it does not finish in time. An unclean exit is an error.
func (s *serverProcess) stop() error {
	if s.stopped {
		return nil
	}
	s.stopped = true
	select {
	case <-s.done:
		return s.exitError()
	default:
	}
	if err := s.cmd.Process.Signal(syscall.SIGTERM); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return fmt.Errorf("signal server: %w", err)
	}
	select {
	case <-s.done:
		return s.exitError()
	case <-time.After(stopTimeout):
		killErr := s.cmd.Process.Kill()
		<-s.done
		return errors.Join(fmt.Errorf("server ignored SIGTERM for %s and was killed", stopTimeout), killErr)
	}
}

func (s *serverProcess) exitError() error {
	if s.waitErr != nil {
		return fmt.Errorf("server exited uncleanly: %w", s.waitErr)
	}
	return nil
}

// rssKiB reads the resident memory of the server from ps, which macOS and
// Linux both provide.
func rssKiB(ctx context.Context, pid int) (int64, error) {
	output, err := exec.CommandContext(ctx, "ps", "-o", "rss=", "-p", strconv.Itoa(pid)).Output() // #nosec G204 G702 -- fixed command, numeric pid
	if err != nil {
		return 0, fmt.Errorf("ps: %w", err)
	}
	value, err := strconv.ParseInt(strings.TrimSpace(string(output)), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse rss %q: %w", output, err)
	}
	return value, nil
}

// logFindings are the lines of the server log that point at trouble.
type logFindings struct {
	Lines         int      `json:"lines"`
	Errors        int      `json:"error_lines"`
	Warnings      int      `json:"warn_lines"`
	Deadlocks     int      `json:"deadlock_lines"`
	PoolExhausted int      `json:"pool_exhaustion_lines"`
	Samples       []string `json:"samples,omitempty"`
}

// The markers find PostgreSQL deadlocks (40P01) and an exhausted pool or
// server (53300 too_many_connections, an acquire that gave up) in the warning
// and error lines; access log lines hold no error text.
var (
	deadlockMarkers = []string{"SQLSTATE 40P01", "deadlock detected"}
	poolMarkers     = []string{"SQLSTATE 53300", "too many clients", "acquire"}
)

// scan reads the JSON log of the server.
func (s *serverProcess) scan() (findings logFindings, err error) {
	file, err := os.Open(filepath.Clean(s.logPath)) // #nosec G703 -- a log this tool created in its work directory
	if err != nil {
		return findings, fmt.Errorf("open server log: %w", err)
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for scanner.Scan() {
		line := scanner.Text()
		findings.Lines++
		isError, isWarning := strings.Contains(line, `"level":"ERROR"`), strings.Contains(line, `"level":"WARN"`)
		if !isError && !isWarning {
			continue
		}
		if isError {
			findings.Errors++
		} else {
			findings.Warnings++
		}
		if containsAny(line, deadlockMarkers) {
			findings.Deadlocks++
		}
		if containsAny(line, poolMarkers) {
			findings.PoolExhausted++
		}
		if len(findings.Samples) < 5 {
			findings.Samples = append(findings.Samples, truncate(line, 400))
		}
	}
	if err = scanner.Err(); err != nil {
		return findings, fmt.Errorf("read server log: %w", err)
	}
	return findings, nil
}

// add merges the findings of another log.
func (f *logFindings) add(other logFindings) {
	f.Lines += other.Lines
	f.Errors += other.Errors
	f.Warnings += other.Warnings
	f.Deadlocks += other.Deadlocks
	f.PoolExhausted += other.PoolExhausted
	f.Samples = append(f.Samples, other.Samples...)
}

// tail returns the last lines of the server log, for startup failures.
func (s *serverProcess) tail(lines int) string {
	raw, err := os.ReadFile(filepath.Clean(s.logPath))
	if err != nil {
		return err.Error()
	}
	all := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	return strings.Join(all[max(0, len(all)-lines):], "\n")
}

func containsAny(s string, needles []string) bool {
	for _, needle := range needles {
		if strings.Contains(s, needle) {
			return true
		}
	}
	return false
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
