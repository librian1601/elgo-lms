// Command loadtest-exam is the M4-06 load test of the live exam engine: a
// class of simulated students rushes one quiz at the same moment, autosaves
// over HTTP and the exam WebSocket, and submits in the last second. Afterwards
// it checks in PostgreSQL that every attempt was graded, that no answer was
// lost and that every grade is right. docs/LOADTEST_M4.md explains the run.
//
// It never touches the development database. It creates a database of its own
// (elgo_lms_loadtest by default), migrates it with goose, builds cmd/server and
// runs it in production mode on a loopback port against that database and a
// separate Redis database, and drops the database again at the end.
//
// Run it from backend/ (make loadtest-exam does). The exit status is 0 only
// when every check passed.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/librian1601/elgo-lms/backend/internal/platform/config"
)

// options are the command line flags.
type options struct {
	students        int
	questions       int
	wsRatio         float64
	waves           int
	timeout         time.Duration
	seedTimeout     time.Duration
	requestTimeout  time.Duration
	baseURL         string
	dbName          string
	maintenanceDB   string
	redisDB         int
	seedConcurrency int
	sessionHistory  int
	poolMaxConns    int
	sampleInterval  time.Duration
	goose           string
	migrations      string
	reportJSON      string
	keep            bool
}

// maxQuestions keeps a whole wave inside one HTTP autosave batch.
const maxQuestions = 100

func parseOptions(args []string, output io.Writer) (options, error) {
	var opts options
	flags := flag.NewFlagSet("loadtest-exam", flag.ContinueOnError)
	flags.SetOutput(output)
	flags.IntVar(&opts.students, "students", 1000, "concurrent students taking the quiz")
	flags.IntVar(&opts.questions, "questions", 10, "questions in the quiz (mcq, multi_select, true_false, short_answer in turn)")
	flags.Float64Var(&opts.wsRatio, "ws-ratio", 0.5, "share of students that autosave over the exam WebSocket; the rest use HTTP")
	flags.IntVar(&opts.waves, "waves", 3, "autosave waves before the duplicate and out-of-order replay (at least 2)")
	flags.DurationVar(&opts.timeout, "timeout", 2*time.Minute, "budget of the measured phases, from the start storm to the submit storm")
	flags.DurationVar(&opts.seedTimeout, "seed-timeout", 5*time.Minute, "budget of seeding users, enrolments and logins")
	flags.DurationVar(&opts.requestTimeout, "request-timeout", 30*time.Second, "timeout of one request or autosave acknowledgement")
	flags.StringVar(&opts.baseURL, "base-url", "http://127.0.0.1:18085", "loopback address the server under test listens on")
	flags.StringVar(&opts.dbName, "db-name", "elgo_lms_loadtest", "throwaway database to create and drop; must end in _loadtest")
	flags.StringVar(&opts.maintenanceDB, "maintenance-db", "postgres", "database to connect to while creating and dropping -db-name")
	flags.IntVar(&opts.redisDB, "redis-db", 15, "Redis database of the run; must differ from REDIS_DB and hold no foreign keys")
	flags.IntVar(&opts.seedConcurrency, "seed-concurrency", 32, "parallel requests while seeding")
	flags.IntVar(&opts.sessionHistory, "session-history", 96,
		"refresh token rotations per student before the exam, as a day of 15-minute access tokens leaves them; 0 for fresh sessions")
	flags.IntVar(&opts.poolMaxConns, "pool-max-conns", 0, "pgxpool size of the server (0 = the server default, max(4, CPUs))")
	flags.DurationVar(&opts.sampleInterval, "sample-interval", 100*time.Millisecond, "how often connections and memory are sampled")
	flags.StringVar(&opts.goose, "goose", "goose", "goose binary that migrates the load test database")
	flags.StringVar(&opts.migrations, "migrations", "sql/migrations", "migration directory, relative to backend/")
	flags.StringVar(&opts.reportJSON, "report-json", "", "also write the report as JSON to this file")
	flags.BoolVar(&opts.keep, "keep", false, "keep the database, Redis keys and server log for inspection")
	if err := flags.Parse(args); err != nil {
		return opts, err
	}

	switch {
	case opts.students < 1:
		return opts, errors.New("-students must be at least 1")
	case opts.questions < 1 || opts.questions > maxQuestions:
		return opts, fmt.Errorf("-questions must be between 1 and %d", maxQuestions)
	case opts.wsRatio < 0 || opts.wsRatio > 1:
		return opts, errors.New("-ws-ratio must be between 0 and 1")
	case opts.waves < 2:
		return opts, errors.New("-waves must be at least 2, so that a late draft can be replayed")
	case opts.timeout <= 0 || opts.seedTimeout <= 0 || opts.requestTimeout <= 0 || opts.sampleInterval <= 0:
		return opts, errors.New("timeouts and -sample-interval must be positive")
	case opts.seedConcurrency < 1:
		return opts, errors.New("-seed-concurrency must be at least 1")
	case opts.sessionHistory < 0:
		return opts, errors.New("-session-history must not be negative")
	case opts.poolMaxConns < 0:
		return opts, errors.New("-pool-max-conns must not be negative")
	}
	if _, err := loopbackPort(opts.baseURL); err != nil {
		return opts, err
	}
	return opts, nil
}

// loopbackPort returns the port of a base URL on this machine. The tool starts
// the server itself, so it never aims at another host.
func loopbackPort(baseURL string) (int, error) {
	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.Scheme != "http" || parsed.Path != "" && parsed.Path != "/" {
		return 0, fmt.Errorf("-base-url %q: must be http://<loopback host>:<port>", baseURL)
	}
	host, rawPort, err := net.SplitHostPort(parsed.Host)
	if err != nil {
		return 0, fmt.Errorf("-base-url %q: needs a port", baseURL)
	}
	if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return 0, fmt.Errorf("-base-url %q: the server under test runs on this machine; use 127.0.0.1", baseURL)
	}
	port, err := strconv.Atoi(rawPort)
	if err != nil || port < 1 || port > 65535 {
		return 0, fmt.Errorf("-base-url %q: invalid port", baseURL)
	}
	return port, nil
}

func main() {
	opts, err := parseOptions(os.Args[1:], os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "loadtest-exam:", err)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	passed, err := run(ctx, opts, os.Stdout, os.Stderr)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "loadtest-exam:", err)
		os.Exit(1)
	}
	if !passed {
		os.Exit(1)
	}
}

// cleanupTimeout bounds stopping the server and dropping the database, which
// happen even after an interrupt.
const cleanupTimeout = 60 * time.Second

// run executes one load test and prints its report. passed is false when a
// check failed; err reports a run that could not be carried out.
func run(ctx context.Context, opts options, stdout, stderr io.Writer) (passed bool, err error) {
	began := time.Now()
	progress := log.New(stderr, "", 0)
	logf := func(format string, args ...any) {
		progress.Printf("[%6.1fs] %s", time.Since(began).Seconds(), fmt.Sprintf(format, args...))
	}
	cfg, err := config.Load(".env", "../.env")
	if err != nil {
		return false, err
	}
	port, err := loopbackPort(opts.baseURL)
	if err != nil {
		return false, err
	}

	workDir, err := os.MkdirTemp("", "elgo-loadtest-*")
	if err != nil {
		return false, fmt.Errorf("create work directory: %w", err)
	}
	defer func() {
		// Keep the server log of a failed run.
		if opts.keep || !passed {
			logf("server log and binary kept in %s", workDir)
			return
		}
		err = errors.Join(err, os.RemoveAll(workDir))
	}()

	logf("building cmd/server")
	binary, err := buildServer(ctx, workDir)
	if err != nil {
		return false, err
	}
	logf("creating and migrating %s; redis database %d", opts.dbName, opts.redisDB)
	env, err := prepareEnvironment(ctx, cfg, opts, logf)
	if err != nil {
		return false, err
	}
	cleaned := false
	defer func() {
		if cleaned {
			return
		}
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
		defer cancel()
		err = errors.Join(err, env.close(cleanupCtx))
	}()

	jwtSecret, err := randomSecret()
	if err != nil {
		return false, err
	}
	spec, err := newServerSpec(binary, workDir, port, cfg, env, opts, jwtSecret)
	if err != nil {
		return false, err
	}
	seeder, err := startServer(ctx, spec, "server-seed.log")
	if err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, seeder.stop()) }()
	logf("seeding server pid %d listening on %s (APP_ENV=production)", seeder.pid(), opts.baseURL)

	seedClient := newAPI(opts.baseURL, opts.seedConcurrency+8, opts.requestTimeout)
	seedCtx, cancelSeed := context.WithTimeout(ctx, opts.seedTimeout)
	w, err := seed(seedCtx, seedClient, env, opts, jwtSecret, logf)
	cancelSeed()
	seedClient.close()
	if err != nil {
		return false, fmt.Errorf("seed: %w", err)
	}
	logf("seeded %d students in %s", len(w.Students), w.Seeding.Round(time.Millisecond))

	// A fresh process takes the exam: its memory is the exam engine's alone,
	// not what the Argon2id hashing of seeding left on the heap, and the exit
	// of the old one flushes the table statistics read below. Sessions and
	// tokens live in PostgreSQL and stay valid.
	if err = seeder.stop(); err != nil {
		return false, fmt.Errorf("stop seeding server: %w", err)
	}
	server, err := startServer(ctx, spec, "server.log")
	if err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, server.stop()) }()
	logf("exam server pid %d listening on %s", server.pid(), opts.baseURL)

	client := newAPI(opts.baseURL, opts.students+64, opts.requestTimeout)
	defer client.close()

	before, err := snapshotStats(ctx, env.pool, env.Name)
	if err != nil {
		return false, err
	}
	mon := newMonitor(env.pool, env.redis, env.Name, server.pid())
	// The first sample is the baseline after seeding, whose Argon2id hashing
	// leaves the heap large.
	mon.setPhase("seeded")
	monitorCtx, stopMonitor := context.WithCancel(ctx)
	monitorDone := make(chan struct{})
	go func() {
		defer close(monitorDone)
		mon.run(monitorCtx, opts.sampleInterval)
	}()

	runCtx, cancelRun := context.WithTimeout(ctx, opts.timeout)
	sc := newScenario(client, w, opts, mon, cfg.FrontendOrigin)
	measured := time.Now()
	sc.run(runCtx, logf)
	elapsed := time.Since(measured)
	timedOut := runCtx.Err() != nil && ctx.Err() == nil
	cancelRun()
	stopMonitor()
	<-monitorDone
	client.close()
	if ctx.Err() != nil {
		return false, fmt.Errorf("interrupted: %w", ctx.Err())
	}

	logf("stopping the server")
	stopErr := server.stop()
	findings, scanErr := server.scan()
	if scanErr != nil {
		return false, scanErr
	}
	seedFindings, scanErr := seeder.scan()
	if scanErr != nil {
		return false, scanErr
	}
	findings.add(seedFindings)
	after, err := snapshotStats(ctx, env.pool, env.Name)
	if err != nil {
		return false, err
	}
	logf("verifying attempts and responses in %s", env.Name)
	checked, err := verify(ctx, env.pool, w, opts.waves)
	if err != nil {
		return false, err
	}

	rep := newReport(opts, w, sc, mon, after.delta(before), checked, findings, elapsed)
	rep.ServerStop = errorText(stopErr)
	rep.TimedOut = timedOut

	if !opts.keep {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
		defer cancel()
		cleaned = true
		if err = env.close(cleanupCtx); err != nil {
			return false, fmt.Errorf("clean up: %w", err)
		}
		exists, keys, leftoverErr := env.leftovers(cleanupCtx, cfg)
		if leftoverErr != nil {
			return false, leftoverErr
		}
		rep.Cleanup = &cleanup{DatabaseDropped: !exists, RedisKeysLeft: keys}
	}

	rep.finish()
	if err = rep.print(stdout); err != nil {
		return false, fmt.Errorf("print report: %w", err)
	}
	if opts.reportJSON != "" {
		if err = rep.writeJSON(opts.reportJSON); err != nil {
			return false, err
		}
		logf("report written to %s", opts.reportJSON)
	}
	return rep.Passed, nil
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
