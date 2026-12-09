package main

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"text/tabwriter"
	"time"
)

// requiredSeries must each succeed for every student.
var requiredSeries = []string{seriesStart, seriesSubmit}

// report is the outcome of one run, printed and optionally written as JSON.
type report struct {
	Config struct {
		Students     int     `json:"students"`
		Questions    int     `json:"questions"`
		WSStudents   int     `json:"ws_students"`
		HTTPStudents int     `json:"http_students"`
		Waves        int     `json:"waves"`
		WSRatio      float64 `json:"ws_ratio"`
		PoolMaxConns string  `json:"server_pool_max_conns"`
		CPUs         int     `json:"cpus"`
		GoVersion    string  `json:"go_version"`
	} `json:"config"`
	Seeding       time.Duration     `json:"seeding_ns"`
	Measured      time.Duration     `json:"measured_ns"`
	TotalRequests int               `json:"measured_requests"`
	Series        []summary         `json:"series"`
	FirstErrors   map[string]string `json:"first_errors,omitempty"`
	Checks        struct {
		SaveMismatches   int64 `json:"save_mismatches"`
		Replays          int64 `json:"replays_sent"`
		ReplaysApplied   int64 `json:"replays_applied"`
		SubmitMismatches int64 `json:"submit_mismatches"`
		ForceSubmits     int64 `json:"force_submits_received"`
		ForceSubmitPeers int64 `json:"sockets_open_at_submit"`
		CloseErrors      int64 `json:"socket_close_errors"`
	} `json:"checks"`
	Peaks        peaks        `json:"peaks"`
	PhasePeaks   []phasePeaks `json:"phase_peaks"`
	Samples      int          `json:"samples"`
	SampleErrors int          `json:"sample_errors"`
	Database     dbStats      `json:"database"`
	Integrity    integrity    `json:"integrity"`
	ServerLog    logFindings  `json:"server_log"`
	ServerStop   string       `json:"server_stop_error,omitempty"`
	TimedOut     bool         `json:"timed_out"`
	Cleanup      *cleanup     `json:"cleanup,omitempty"`
	Failures     []string     `json:"failures"`
	Warnings     []string     `json:"warnings"`
	Passed       bool         `json:"passed"`
}

type cleanup struct {
	DatabaseDropped bool  `json:"database_dropped"`
	RedisKeysLeft   int64 `json:"redis_keys_left"`
}

func newReport(opts options, w *world, sc *scenario, mon *monitor, stats dbStats, checked integrity,
	findings logFindings, measured time.Duration,
) *report {
	r := &report{Seeding: w.Seeding, Measured: measured, Database: stats, Integrity: checked, ServerLog: findings}
	r.Config.Students, r.Config.Questions, r.Config.Waves, r.Config.WSRatio = opts.students, opts.questions, opts.waves, opts.wsRatio
	for _, st := range w.Students {
		if st.UseWS {
			r.Config.WSStudents++
		}
	}
	r.Config.HTTPStudents = opts.students - r.Config.WSStudents
	r.Config.CPUs, r.Config.GoVersion = runtime.NumCPU(), runtime.Version()
	r.Config.PoolMaxConns = fmt.Sprintf("default (max(4, CPUs) = %d)", max(4, runtime.NumCPU()))
	if opts.poolMaxConns > 0 {
		r.Config.PoolMaxConns = fmt.Sprint(opts.poolMaxConns)
	}

	r.Series = sc.summaries()
	for _, line := range r.Series {
		if line.Name != seriesLobby {
			r.TotalRequests += line.Requests
		}
	}
	r.FirstErrors = sc.firstErrors()
	c := &sc.checks
	r.Checks.SaveMismatches, r.Checks.Replays, r.Checks.ReplaysApplied = c.saveMismatches.Load(), c.replays.Load(), c.replaysApplied.Load()
	r.Checks.SubmitMismatches, r.Checks.ForceSubmits = c.submitMismatches.Load(), c.forceSubmits.Load()
	r.Checks.ForceSubmitPeers, r.Checks.CloseErrors = c.forceSubmitPeers.Load(), c.closeErrors.Load()

	var sampleErr error
	r.Peaks, r.PhasePeaks, r.Samples, r.SampleErrors, sampleErr = mon.result()
	if sampleErr != nil {
		r.Warnings = append(r.Warnings, "resource sampling failed "+fmt.Sprint(r.SampleErrors)+" times: "+sampleErr.Error())
	}
	return r
}

// finish decides whether the run passed.
func (r *report) finish() {
	fail := func(format string, args ...any) { r.Failures = append(r.Failures, fmt.Sprintf(format, args...)) }
	for _, line := range r.Series {
		if line.failures() > 0 {
			fail("%s: %d of %d requests failed (4xx %d, 5xx %d, timeout %d, transport %d)",
				line.Name, line.failures(), line.Requests, line.Client, line.Server, line.Timeout, line.Transport)
		}
	}
	for _, name := range requiredSeries {
		idx := slices.IndexFunc(r.Series, func(s summary) bool { return s.Name == name })
		if idx < 0 || r.Series[idx].OK != r.Config.Students {
			ok := 0
			if idx >= 0 {
				ok = r.Series[idx].OK
			}
			fail("%s: %d of %d students succeeded", name, ok, r.Config.Students)
		}
	}
	if r.Checks.SaveMismatches > 0 {
		fail("%d autosaves were not stored at the seq that was sent", r.Checks.SaveMismatches)
	}
	if r.Checks.ReplaysApplied > 0 {
		fail("%d of %d duplicate or late autosaves changed a stored answer", r.Checks.ReplaysApplied, r.Checks.Replays)
	}
	if r.Checks.SubmitMismatches > 0 {
		fail("%d submits did not return a graded attempt with the expected score", r.Checks.SubmitMismatches)
	}
	if r.Database.Deadlocks > 0 || r.ServerLog.Deadlocks > 0 {
		fail("deadlocks: %d in pg_stat_database, %d in the server log", r.Database.Deadlocks, r.ServerLog.Deadlocks)
	}
	if r.ServerLog.PoolExhausted > 0 {
		fail("%d server log lines report an exhausted connection pool", r.ServerLog.PoolExhausted)
	}
	if r.ServerLog.Errors > 0 {
		fail("%d error lines in the server log", r.ServerLog.Errors)
	}
	if !r.Integrity.ok() {
		fail("data integrity check failed (see integrity)")
	}
	if r.ServerStop != "" {
		fail("server did not stop cleanly: %s", r.ServerStop)
	}
	if r.TimedOut {
		fail("the measured phases ran out of -timeout")
	}
	if r.Cleanup != nil && (!r.Cleanup.DatabaseDropped || r.Cleanup.RedisKeysLeft > 0) {
		fail("cleanup incomplete: database dropped=%v, redis keys left=%d", r.Cleanup.DatabaseDropped, r.Cleanup.RedisKeysLeft)
	}
	// Realtime delivery is at most once by design; the answer is in the
	// database either way, so a missed signal is worth a warning only.
	if r.Checks.ForceSubmits < r.Checks.ForceSubmitPeers {
		r.Warnings = append(r.Warnings, fmt.Sprintf("%d of %d open sockets did not hear exam.force_submit",
			r.Checks.ForceSubmitPeers-r.Checks.ForceSubmits, r.Checks.ForceSubmitPeers))
	}
	if r.Checks.CloseErrors > 0 {
		r.Warnings = append(r.Warnings, fmt.Sprintf("%d sockets did not close cleanly", r.Checks.CloseErrors))
	}
	r.Passed = len(r.Failures) == 0
}

func ms(d time.Duration) string {
	return fmt.Sprintf("%.1f", float64(d.Microseconds())/1000)
}

// errWriter keeps the first write error, so that printing reads straight.
type errWriter struct {
	w   io.Writer
	err error
}

func (e *errWriter) printf(format string, args ...any) {
	if e.err == nil {
		_, e.err = fmt.Fprintf(e.w, format, args...)
	}
}

func (r *report) print(out io.Writer) error {
	w := &errWriter{w: out}
	p := func(format string, args ...any) { w.printf(format+"\n", args...) }
	c := r.Config
	p("")
	p("== elgo-lms exam load test (M4-06) ==")
	p("students=%d (ws=%d, http=%d) questions=%d waves=%d server pool_max_conns=%s cpus=%d %s",
		c.Students, c.WSStudents, c.HTTPStudents, c.Questions, c.Waves, c.PoolMaxConns, c.CPUs, c.GoVersion)
	p("seeding (users, enrolments, logins; not measured): %s", r.Seeding.Round(time.Millisecond))
	p("measured phases: %s, %d requests (%.0f req/s overall)", r.Measured.Round(time.Millisecond),
		r.TotalRequests, float64(r.TotalRequests)/max(r.Measured.Seconds(), 1e-9))
	p("")

	table := tabwriter.NewWriter(out, 0, 0, 2, ' ', tabwriter.AlignRight)
	rows := &errWriter{w: table}
	rows.printf("series\trequests\t2xx\t4xx\t5xx\ttimeout\terror\treq/s\tmin ms\tp50 ms\tp95 ms\tp99 ms\tmax ms\twall ms\t\n")
	for _, s := range r.Series {
		rows.printf("%s\t%d\t%d\t%d\t%d\t%d\t%d\t%.0f\t%s\t%s\t%s\t%s\t%s\t%s\t\n",
			s.Name, s.Requests, s.OK, s.Client, s.Server, s.Timeout, s.Transport, s.RPS,
			ms(s.Min), ms(s.P50), ms(s.P95), ms(s.P99), ms(s.Max), ms(s.Wall))
	}
	if rows.err == nil {
		rows.err = table.Flush()
	}
	if rows.err != nil && w.err == nil {
		w.err = rows.err
	}
	for _, s := range r.Series {
		if len(s.Codes) > 0 {
			p("  %s failures: %v", s.Name, s.Codes)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(r.FirstErrors)) {
		p("  first %s error: %s", name, r.FirstErrors[name])
	}

	ch := r.Checks
	p("")
	p("idempotency: %d autosaves stored off their seq; %d duplicate/late replays sent, %d applied",
		ch.SaveMismatches, ch.Replays, ch.ReplaysApplied)
	p("submit results: %d not graded at the expected score", ch.SubmitMismatches)
	p("realtime: %d/%d open sockets received exam.force_submit after their submit", ch.ForceSubmits, ch.ForceSubmitPeers)

	p("")
	p("resources (peak, %d samples): server pg connections=%d active=%d lock waits=%d, redis clients=%d, server RSS=%.1f MiB",
		r.Samples, r.Peaks.PGConnections, r.Peaks.PGActive, r.Peaks.PGLockWaits, r.Peaks.RedisClients, r.Peaks.ServerRSSMiB)
	for _, ph := range r.PhasePeaks {
		p("  %-10s pg=%d active=%d lock_waits=%d redis=%d rss=%.1f MiB",
			ph.Phase, ph.PGConnections, ph.PGActive, ph.PGLockWaits, ph.RedisClients, ph.ServerRSSMiB)
	}
	db := r.Database
	p("postgres: deadlocks=%d commits=%d rollbacks=%d multixacts=%d temp_bytes=%d",
		db.Deadlocks, db.Commits, db.Rollbacks, db.MultiXactID, db.TempBytes)
	for _, name := range slices.Sorted(maps.Keys(db.Tables)) {
		t := db.Tables[name]
		if t.SeqScans+t.IndexScans+t.Inserts+t.Updates == 0 {
			continue
		}
		p("  %-16s seq_scan=%d (rows %d) idx_scan=%d ins=%d upd=%d (hot %d) dead=%d live=%d",
			name, t.SeqScans, t.SeqRows, t.IndexScans, t.Inserts, t.Updates, t.HotUpdates, t.DeadTuples, t.LiveTuples)
	}

	in := r.Integrity
	p("")
	p("integrity: graded %d/%d attempts %v; responses %d/%d; missing attempts=%d extra=%d wrong reason=%d",
		in.Graded, in.Students, in.Statuses, in.Responses, in.ExpectedResponses, in.MissingAttempts, in.ExtraAttempts, in.WrongSubmitReason)
	p("           lost answers=%d phantom answers=%d missing responses=%d wrong grades=%d wrong scores=%d",
		in.LostAnswers, in.PhantomAnswers, in.MissingResponses, in.WrongGrades, in.WrongScores)
	for _, sample := range in.Samples {
		p("  %s", sample)
	}
	p("server log: %d lines, %d errors, %d warnings, %d deadlock, %d pool exhaustion",
		r.ServerLog.Lines, r.ServerLog.Errors, r.ServerLog.Warnings, r.ServerLog.Deadlocks, r.ServerLog.PoolExhausted)
	for _, sample := range r.ServerLog.Samples {
		p("  %s", sample)
	}
	if r.Cleanup != nil {
		p("cleanup: database dropped=%v, redis keys left=%d", r.Cleanup.DatabaseDropped, r.Cleanup.RedisKeysLeft)
	}
	for _, warning := range r.Warnings {
		p("WARNING: %s", warning)
	}
	for _, failure := range r.Failures {
		p("FAIL: %s", failure)
	}
	if r.Passed {
		p("RESULT: PASS")
	} else {
		p("RESULT: FAIL (%s)", strings.Join(r.Failures, "; "))
	}
	return w.err
}

func (r *report) writeJSON(path string) error {
	raw, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return fmt.Errorf("encode report: %w", err)
	}
	if err = os.WriteFile(filepath.Clean(path), append(raw, '\n'), 0o600); err != nil {
		return fmt.Errorf("write report: %w", err)
	}
	return nil
}
