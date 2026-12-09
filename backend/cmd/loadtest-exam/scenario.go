package main

import (
	"context"
	"maps"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/realtime"
)

// Names of the measured series.
const (
	seriesLobby        = "lobby"
	seriesStart        = "start"
	seriesTicket       = "ws_ticket"
	seriesConnect      = "ws_connect"
	seriesAutosaveHTTP = "autosave_http"
	seriesAutosaveWS   = "autosave_ws"
	seriesSubmit       = "submit"
)

// seriesOrder is the order of the report.
var seriesOrder = []string{
	seriesLobby, seriesStart, seriesTicket, seriesConnect, seriesAutosaveHTTP, seriesAutosaveWS, seriesSubmit,
}

// forceSubmitWait is how long sockets may take to hear of their submit.
const forceSubmitWait = 5 * time.Second

// checks counts answers of the server that contradict what was sent.
type checks struct {
	// Saves of a new seq that were not applied, or not stored at that seq.
	saveMismatches atomic.Int64
	// Duplicate and stale replays sent, and those that changed the answer.
	replays        atomic.Int64
	replaysApplied atomic.Int64
	// Submits whose result was not graded at the expected score.
	submitMismatches atomic.Int64
	// Sockets told of their own submit, and sockets that were open for it.
	forceSubmits     atomic.Int64
	forceSubmitPeers atomic.Int64
	closeErrors      atomic.Int64
}

// scenario is one exam rush over a seeded world.
type scenario struct {
	api     *api
	world   *world
	opts    options
	monitor *monitor
	series  map[string]*series
	checks  checks
	origin  string

	errMu     sync.Mutex
	firstErrs map[string]string
}

func newScenario(a *api, w *world, opts options, mon *monitor, origin string) *scenario {
	s := &scenario{
		api: a, world: w, opts: opts, monitor: mon, series: map[string]*series{}, origin: origin,
		firstErrs: map[string]string{},
	}
	for _, name := range seriesOrder {
		s.series[name] = newSeries()
	}
	return s
}

// burst runs fn for every student at the same instant: each goroutine is
// parked before all are released together, the way a class reacts to "start"
// or the last seconds of an exam.
func (s *scenario) burst(ctx context.Context, take func(*student) bool, fn func(context.Context, *student)) time.Duration {
	release := make(chan struct{})
	var ready, done sync.WaitGroup
	for _, st := range s.world.Students {
		if !take(st) {
			continue
		}
		ready.Add(1)
		done.Go(func() {
			ready.Done()
			select {
			case <-release:
			case <-ctx.Done():
				return
			}
			fn(ctx, st)
		})
	}
	ready.Wait()
	start := time.Now()
	close(release)
	done.Wait()
	return time.Since(start)
}

func everyone(*student) bool { return true }

func started(st *student) bool { return st.Started }

// run plays the phases in order. A phase is cut short only by ctx.
func (s *scenario) run(ctx context.Context, logf func(string, ...any)) {
	s.monitor.setPhase(seriesLobby)
	took := s.burst(ctx, everyone, s.lobby)
	logf("lobby: %d students opened the quiz in %s", len(s.world.Students), took.Round(time.Millisecond))

	s.monitor.setPhase(seriesStart)
	took = s.burst(ctx, everyone, s.start)
	logf("start storm: %d attempts in %s", s.countStarted(), took.Round(time.Millisecond))

	s.monitor.setPhase(seriesConnect)
	took = s.burst(ctx, func(st *student) bool { return st.Started && st.UseWS }, s.connect)
	logf("ws connect: %d sockets in %s", s.countSockets(), took.Round(time.Millisecond))

	s.monitor.setPhase("autosave")
	for wave := 1; wave <= s.opts.waves; wave++ {
		took = s.burst(ctx, started, func(ctx context.Context, st *student) { s.saveWave(ctx, st, wave) })
		logf("autosave wave %d/%d in %s", wave, s.opts.waves, took.Round(time.Millisecond))
	}
	took = s.burst(ctx, started, s.replay)
	logf("duplicate and out-of-order replay in %s", took.Round(time.Millisecond))

	s.monitor.setPhase(seriesSubmit)
	took = s.burst(ctx, started, s.submit)
	logf("submit storm: %d submits in %s", s.countSubmitted(), took.Round(time.Millisecond))

	s.monitor.setPhase("teardown")
	s.awaitForceSubmits(ctx)
}

// lobby opens the quiz page, as students do before they start. It also opens
// the keep-alive connection of each simulated browser.
func (s *scenario) lobby(ctx context.Context, st *student) {
	var quiz generated.QuizDetail
	err := s.api.timed(ctx, s.series[seriesLobby], http.MethodGet,
		"/api/v1/quizzes/"+s.world.QuizID.String(), st.Token, nil, &quiz)
	if err != nil {
		s.logFirst(seriesLobby, err)
	}
}

func (s *scenario) start(ctx context.Context, st *student) {
	var attempt generated.Attempt
	err := s.api.timed(ctx, s.series[seriesStart], http.MethodPost,
		"/api/v1/quizzes/"+s.world.QuizID.String()+"/attempts", st.Token, nil, &attempt)
	if err != nil {
		s.logFirst(seriesStart, err)
		return
	}
	st.AttemptID, st.Started = attempt.Id, true
}

func (s *scenario) connect(ctx context.Context, st *student) {
	socket, err := dialExam(ctx, s.api, s.origin, st.Token, st.AttemptID,
		s.series[seriesTicket], s.series[seriesConnect], s.opts.requestTimeout)
	if err != nil {
		s.logFirst(seriesConnect, err)
		return
	}
	st.socket = socket
}

// saveWave sends the student's answers of one wave: drafts first, the final
// answers in the last wave. Students without a socket save over HTTP in one
// batch, as the exam runner's fallback does.
func (s *scenario) saveWave(ctx context.Context, st *student, wave int) {
	var inputs []generated.AnswerInput
	for _, spec := range s.world.Questions {
		final := finalState(st.Index, spec.Index)
		if final == stateBlank {
			continue
		}
		inputs = append(inputs, generated.AnswerInput{
			QuestionId: spec.ID, Seq: int64(wave), AnswerPayload: waveAnswer(spec, final, wave, s.opts.waves),
		})
	}
	if len(inputs) == 0 {
		return
	}
	if st.socket != nil {
		for _, input := range inputs {
			stored, ok := s.saveWS(ctx, st, input)
			if ok && stored != input.Seq {
				s.checks.saveMismatches.Add(1)
			}
		}
		return
	}
	if saved, ok := s.saveHTTP(ctx, st, inputs); ok {
		for _, item := range saved {
			if !item.Applied || item.Seq != int64(wave) {
				s.checks.saveMismatches.Add(1)
			}
		}
	}
}

// replay sends answers again that the server must ignore: the final answer
// a second time, and the draft before it, arriving late. Socket students send
// the late draft over the socket and the duplicate over HTTP, as a client
// does that retries over HTTP while an acknowledgement is still under way.
func (s *scenario) replay(ctx context.Context, st *student) {
	waves := s.opts.waves
	var duplicates, late []generated.AnswerInput
	for _, spec := range s.world.Questions {
		final := finalState(st.Index, spec.Index)
		if final == stateBlank {
			continue
		}
		duplicates = append(duplicates, generated.AnswerInput{
			QuestionId: spec.ID, Seq: int64(waves), AnswerPayload: answerFor(spec, final),
		})
		late = append(late, generated.AnswerInput{
			QuestionId: spec.ID, Seq: int64(waves - 1), AnswerPayload: draftFor(spec, final),
		})
	}
	if len(duplicates) == 0 {
		return
	}
	expect := func(applied bool, stored int64) {
		s.checks.replays.Add(1)
		if applied || stored != int64(waves) {
			s.checks.replaysApplied.Add(1)
		}
	}

	if st.socket != nil {
		for _, input := range late {
			if stored, ok := s.saveWS(ctx, st, input); ok {
				expect(false, stored)
			}
		}
	} else if saved, ok := s.saveHTTP(ctx, st, late); ok {
		for _, item := range saved {
			expect(item.Applied, item.Seq)
		}
	}
	if saved, ok := s.saveHTTP(ctx, st, duplicates); ok {
		for _, item := range saved {
			expect(item.Applied, item.Seq)
		}
	}
}

func (s *scenario) saveHTTP(ctx context.Context, st *student, inputs []generated.AnswerInput) ([]generated.SavedResponse, bool) {
	var result generated.SaveResponsesResult
	err := s.api.timed(ctx, s.series[seriesAutosaveHTTP], http.MethodPut,
		"/api/v1/quiz-attempts/"+st.AttemptID.String()+"/responses", st.Token,
		generated.SaveResponsesRequest{Responses: inputs}, &result)
	if err != nil {
		s.logFirst(seriesAutosaveHTTP, err)
		return nil, false
	}
	if len(result.Saved) != len(inputs) {
		s.checks.saveMismatches.Add(int64(len(inputs)))
		return nil, false
	}
	return result.Saved, true
}

func (s *scenario) saveWS(ctx context.Context, st *student, input generated.AnswerInput) (int64, bool) {
	start := time.Now()
	stored, err := st.socket.autosave(ctx, realtime.AttemptRoom(st.AttemptID), input.QuestionId, input.Seq,
		input.AnswerPayload, s.opts.requestTimeout)
	result, code := wsOutcome(err)
	s.series[seriesAutosaveWS].observe(start, result, code)
	if err != nil {
		s.logFirst(seriesAutosaveWS, err)
		return 0, false
	}
	return stored, true
}

// submit ends the attempt. Results show immediately, so the answer carries the
// grade, which must already match the expectation.
func (s *scenario) submit(ctx context.Context, st *student) {
	var attempt generated.Attempt
	err := s.api.timed(ctx, s.series[seriesSubmit], http.MethodPost,
		"/api/v1/quiz-attempts/"+st.AttemptID.String()+"/submit", st.Token, nil, &attempt)
	if err != nil {
		s.logFirst(seriesSubmit, err)
		return
	}
	st.Submitted = true
	want := expectedScore(s.world.Questions, st.Index, s.opts.waves)
	if attempt.Status != "graded" || attempt.Score == nil || !samePoints(*attempt.Score, want) {
		s.checks.submitMismatches.Add(1)
	}
}

// awaitForceSubmits gives each open socket a moment to hear that its attempt
// was submitted, then closes every socket.
func (s *scenario) awaitForceSubmits(ctx context.Context) {
	deadline := time.After(forceSubmitWait)
	var wg sync.WaitGroup
	for _, st := range s.world.Students {
		if st.socket == nil {
			continue
		}
		wg.Go(func() {
			if st.Submitted {
				s.checks.forceSubmitPeers.Add(1)
				select {
				case <-st.socket.forced:
					s.checks.forceSubmits.Add(1)
				case <-deadline:
				case <-ctx.Done():
				}
			}
			if err := st.socket.close(); err != nil {
				s.checks.closeErrors.Add(1)
			}
			st.socket = nil
		})
	}
	wg.Wait()
}

// logFirst keeps the first error of each series for the report.
func (s *scenario) logFirst(name string, err error) {
	s.errMu.Lock()
	defer s.errMu.Unlock()
	if _, seen := s.firstErrs[name]; !seen {
		s.firstErrs[name] = err.Error()
	}
}

func (s *scenario) firstErrors() map[string]string {
	s.errMu.Lock()
	defer s.errMu.Unlock()
	return maps.Clone(s.firstErrs)
}

func (s *scenario) countStarted() int {
	return s.count(func(st *student) bool { return st.Started })
}

func (s *scenario) countSubmitted() int {
	return s.count(func(st *student) bool { return st.Submitted })
}

func (s *scenario) countSockets() int {
	return s.count(func(st *student) bool { return st.socket != nil })
}

func (s *scenario) count(match func(*student) bool) int {
	n := 0
	for _, st := range s.world.Students {
		if match(st) {
			n++
		}
	}
	return n
}

// summaries returns the report lines of the series that saw requests.
func (s *scenario) summaries() []summary {
	out := make([]summary, 0, len(seriesOrder))
	for _, name := range seriesOrder {
		if line := s.series[name].summarize(name); line.Requests > 0 {
			out = append(out, line)
		}
	}
	return out
}
