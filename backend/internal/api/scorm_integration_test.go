package api

// Integration tests for M7-03 Wave 4B: SCORM packages, from the upload over the
// runtime on the isolated /pkg route to attempts, the gradebook, completion, the
// recycle bin and the orphan cleanup.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/course"
	"github.com/librian1601/elgo-lms/backend/internal/modules/scorm"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgserve"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip/pkgziptest"
)

type scormValues = generated.ScormValues

const scormPage = "<!DOCTYPE html>\n<html><head><title>SCO</title></head><body><script src=\"sco.js\"></script></body></html>"

// scormZip builds a package whose items open index.html, unless they name
// another resource. The SCOs are given as item elements.
func scormZip(t *testing.T, version, items string, extra ...zipEntry) []byte {
	t.Helper()
	namespace, attribute, stated := "http://www.adlnet.org/xsd/adlcp_rootv1p2", "scormtype", "1.2"
	if version == scorm.Version2004 {
		namespace, attribute, stated = "http://www.adlnet.org/xsd/adlcp_v1p3", "scormType", "2004 4th Edition"
	}
	manifest := `<?xml version="1.0" encoding="UTF-8"?>
<manifest identifier="M" xmlns="http://www.imsglobal.org/xsd/imscp_v1p1" xmlns:adlcp="` + namespace + `" xmlns:imsss="http://www.imsglobal.org/xsd/imsss">
  <metadata><schema>ADL SCORM</schema><schemaversion>` + stated + `</schemaversion></metadata>
  <organizations default="O"><organization identifier="O"><title>Keselamatan Lab</title>` + items + `</organization></organizations>
  <resources>
    <resource identifier="SCO" type="webcontent" adlcp:` + attribute + `="sco" href="index.html"/>
    <resource identifier="ASSET" type="webcontent" adlcp:` + attribute + `="asset" href="baca.html"/>
  </resources>
</manifest>`
	return pkgziptest.Zip(t, append([]zipEntry{
		{Name: "imsmanifest.xml", Body: manifest}, {Name: "index.html", Body: scormPage}, {Name: "sco.js", Body: "run()"},
		{Name: "baca.html", Body: "<p>Bacaan</p>"},
	}, extra...)...)
}

const oneSCO = `<item identifier="sco" identifierref="SCO"><title>Modul</title></item>`

func scormPath(activityID uuid.UUID, rest ...string) string {
	return "/api/v1/scorm/" + activityID.String() + strings.Join(append([]string{""}, rest...), "/")
}

func (it *integration) newScorm(t *testing.T, c classroom, archive []byte, fields map[string]string) generated.ScormDetail {
	t.Helper()
	form := map[string]string{"title": "Paket Lab"}
	for name, value := range fields {
		form[name] = value
	}
	created := it.upload(t, c.teacher.token, coursePath(c.course.Id, "sections", c.week.Id.String(), "scorm"), "lab.zip", archive, form)
	if created.status != http.StatusCreated {
		t.Fatalf("create = %d %s", created.status, created.body)
	}
	return decode[generated.ScormDetail](t, created)
}

func (it *integration) getScorm(t *testing.T, token string, id uuid.UUID) generated.ScormDetail {
	t.Helper()
	return decode[generated.ScormDetail](t, it.expect(t, http.StatusOK, call{method: http.MethodGet, path: scormPath(id), token: token}))
}

func (it *integration) patchScorm(t *testing.T, c classroom, id uuid.UUID, fields map[string]string) generated.ScormDetail {
	t.Helper()
	updated := it.patchPackage(t, c.teacher.token, scormPath(id), fields, nil)
	if updated.status != http.StatusOK {
		t.Fatalf("update = %d %s", updated.status, updated.body)
	}
	return decode[generated.ScormDetail](t, updated)
}

func launchScormCall(token string, id uuid.UUID, scoID ...string) call {
	body := generated.LaunchScormRequest{}
	if len(scoID) > 0 {
		body.ScoId = &scoID[0]
	}
	return call{method: http.MethodPost, path: scormPath(id, "launch"), token: token, body: body}
}

func (it *integration) launchScorm(t *testing.T, token string, id uuid.UUID, scoID ...string) generated.ScormLaunch {
	t.Helper()
	return decode[generated.ScormLaunch](t, it.expect(t, http.StatusOK, launchScormCall(token, id, scoID...)))
}

func commitCall(token string, id, attemptID uuid.UUID, values scormValues) call {
	return call{
		method: http.MethodPost, path: scormPath(id, "attempts", attemptID.String(), "commit"), token: token,
		body: generated.CommitScormRequest{ScoId: "sco", Values: values},
	}
}

func terminateCall(token string, id, attemptID uuid.UUID, scoID string, values scormValues) call {
	return call{
		method: http.MethodPost, path: scormPath(id, "attempts", attemptID.String(), "terminate"), token: token,
		body: generated.TerminateScormRequest{ScoId: scoID, Values: &values, TerminatedBySco: refOf(true)},
	}
}

// playScorm goes through one whole attempt and returns it.
func (it *integration) playScorm(t *testing.T, token string, id uuid.UUID, values scormValues) generated.ScormAttempt {
	t.Helper()
	launch := it.launchScorm(t, token, id)
	return decode[generated.ScormAttempt](t, it.expect(t, http.StatusOK,
		terminateCall(token, id, launch.Attempt.MustGet().Id, launch.ScoId, values)))
}

type scormInit struct {
	Nonce   string            `json:"nonce"`
	Version string            `json:"version"`
	SCOID   string            `json:"sco_id"`
	Values  map[string]string `json:"values"`
}

var scormInitElement = regexp.MustCompile(`<head><script type="application/json" id="__elgo_scorm_init">([^<]*)</script><script src="([^"]*)"></script>`)

// openPage loads a page the way the sandboxed frame does, and returns the state
// the runtime starts from.
func (it *integration) openPage(t *testing.T, launch generated.ScormLaunch) (page reply, state scormInit) {
	t.Helper()
	page = it.expect(t, http.StatusOK, call{method: http.MethodGet, path: launch.BasePath + launch.Href, origin: "null"})
	found := scormInitElement.FindSubmatch(page.body)
	if found == nil {
		t.Fatalf("no runtime in the head of the page:\n%s", page.body)
	}
	if err := json.Unmarshal(found[1], &state); err != nil {
		t.Fatalf("state of the runtime: %v", err)
	}
	if string(found[2]) != launch.BasePath+"__elgo_scorm_api.js" || state.Nonce != launch.Nonce || state.SCOID != launch.ScoId {
		t.Errorf("runtime = %s, state %+v, launch %+v", found[2], state, launch)
	}
	return page, state
}

func TestIntegrationScormRuntimeIsIsolated(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	if _, err := it.pool.Exec(t.Context(), "UPDATE users SET first_name = '</script><script>alert(1)', last_name = '' WHERE id = $1", c.student.ID); err != nil {
		t.Fatalf("rename: %v", err)
	}
	created := it.newScorm(t, c, scormZip(t, scorm.Version12, `<item identifier="intro" identifierref="ASSET"><title>Pengantar</title></item>`+oneSCO), nil)
	id := created.Activity.Id
	launch := it.launchScorm(t, c.student.token, id)
	if launch.ScoId != "sco" || launch.Mode != generated.ScormModeNormal || launch.RevisionId != created.Package.RevisionId ||
		launch.BasePath != "/pkg/"+launch.Token+"/" || len(launch.Nonce) < 20 ||
		time.Until(launch.ExpiresAt) > pkgserve.TokenTTL || time.Until(launch.ExpiresAt) < pkgserve.TokenTTL-time.Minute {
		t.Errorf("launch = %+v", launch)
	}

	page, state := it.openPage(t, launch)
	policy := page.header.Get("Content-Security-Policy")
	for _, directive := range []string{"sandbox allow-scripts allow-forms;", "connect-src 'none';", "script-src 'self' 'unsafe-inline';", "frame-ancestors 'self'"} {
		if !strings.Contains(policy, directive) {
			t.Errorf("Content-Security-Policy %q lacks %q", policy, directive)
		}
	}
	if strings.Contains(policy, "allow-same-origin") || page.header.Get("X-Content-Type-Options") != "nosniff" ||
		page.header.Get("Cache-Control") != "no-store" || page.header.Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("headers = %v", page.header)
	}
	// A name cannot leave the state element, and no more than the name is there.
	if state.Version != "1.2" || state.Values["cmi.core.student_name"] != "</script><script>alert(1)" ||
		state.Values["cmi.core.student_id"] != c.student.ID.String() || state.Values["cmi.core.entry"] != "ab-initio" ||
		strings.Contains(string(page.body), "alert(1)</script>") || strings.Contains(string(page.body), c.student.Email) {
		t.Errorf("state = %+v in\n%s", state, page.body)
	}
	runtime := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: launch.BasePath + "__elgo_scorm_api.js", origin: "null"})
	if !strings.Contains(string(runtime.body), "LMSInitialize") || runtime.header.Get("Content-Type") != "text/javascript; charset=utf-8" ||
		!strings.Contains(runtime.header.Get("Content-Security-Policy"), "connect-src 'none'") {
		t.Errorf("runtime = %.80q %v", runtime.body, runtime.header)
	}
	if script := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: launch.BasePath + "sco.js", origin: "null"}); string(script.body) != "run()" {
		t.Errorf("a file of the package = %q", script.body)
	}

	// Neither another token nor an old one opens anything, the runtime included.
	signer, err := pkgserve.NewSigner(integrationSecret)
	if err != nil {
		t.Fatalf("NewSigner: %v", err)
	}
	expired, err := signer.Sign(pkgserve.Claims{
		Kind: scorm.KindScorm, ActivityID: id, RevisionID: launch.RevisionId, UserID: c.student.ID, ExpiresAt: time.Now().Add(-time.Second),
	})
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}
	for _, token := range []string{expired, launch.Token[1:], launch.Token[:len(launch.Token)-4] + "AAAA"} {
		for _, name := range []string{"index.html", "__elgo_scorm_api.js"} {
			denied := it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: "/pkg/" + token + "/" + name})
			if !strings.Contains(denied.header.Get("Content-Security-Policy"), "sandbox allow-scripts allow-forms;") || strings.Contains(string(denied.body), "nonce") {
				t.Errorf("refusal = %q %v", denied.body, denied.header)
			}
		}
	}

	// Pages of an IMS Content Package stay as they were uploaded.
	plain := it.launch(t, c.student.token, newImscp(t, it, c).Activity.Id)
	untouched := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: plain.BasePath + "index.html"})
	if want := `<link rel="stylesheet" href="./assets/style.css"><p>Pengantar</p>`; string(untouched.body) != want {
		t.Errorf("page of a content package = %q", untouched.body)
	}
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: plain.BasePath + "__elgo_scorm_api.js"})

	// Staff look at the content without an attempt.
	browse := it.launchScorm(t, c.teacher.token, id, "intro")
	if browse.Mode != generated.ScormModeBrowse || !browse.Attempt.IsNull() || browse.Href != "baca.html" {
		t.Errorf("launch of the teacher = %+v", browse)
	}
	browse = it.launchScorm(t, c.teacher.token, id)
	if _, state = it.openPage(t, browse); state.Values["cmi.core.lesson_mode"] != "browse" || state.Values["cmi.core.credit"] != "no-credit" {
		t.Errorf("state for the teacher = %+v", state)
	}
	if n := it.countRows(t, "SELECT count(*) FROM scorm_attempts WHERE activity_id = $1 AND user_id = $2", id, c.teacher.ID); n != 0 {
		t.Errorf("looking at the content made %d attempts", n)
	}
}

func TestIntegrationScorm12Attempt(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	created := it.newScorm(t, c, scormZip(t, scorm.Version12, oneSCO), map[string]string{"max_score": "50", "summary": "Lab"})
	id := created.Activity.Id
	if created.Activity.Kind != generated.ActivityKindScorm || created.Package.Version != generated.ScormVersion12 || created.Package.ScoCount != 1 ||
		created.Package.ManifestTitle != "Keselamatan Lab" || created.Package.FileCount != 4 || created.Package.DefaultScoId != "sco" ||
		created.Settings.MaxScore != 50 || !created.Settings.MaxAttempts.IsNull() || created.Settings.GradingMethod != generated.ScormGradingHighest {
		t.Errorf("created = %+v", created)
	}
	it.requireSubmit(t, c, id)
	events := it.events(scorm.EventScormGraded, scorm.EventScormCompleted)

	// LMSInitialize, some work, LMSCommit; then the browser is closed.
	launch := it.launchScorm(t, c.student.token, id)
	attempt := launch.Attempt.MustGet()
	if attempt.AttemptNumber != 1 || attempt.Status != generated.ScormAttemptInProgress || attempt.CompletionStatus != generated.ScormCompletionNotAttempted {
		t.Errorf("new attempt = %+v", attempt)
	}
	saved := decode[generated.ScormAttempt](t, it.expect(t, http.StatusOK, commitCall(c.student.token, id, attempt.Id, scormValues{
		"cmi.core.lesson_status": "incomplete", "cmi.core.lesson_location": "slide-3", "cmi.suspend_data": "a=1;</script>",
		"cmi.core.score.raw": "10", "cmi.core.score.max": "100", "cmi.core.session_time": "00:01:30",
	})))
	if saved.CompletionStatus != generated.ScormCompletionIncomplete || !nullableIs(saved.Score, 5) || saved.TotalTimeSeconds != 0 {
		t.Errorf("after the first commit = %+v", saved)
	}
	assertNoEvent(t, events) // the score of content under way is no grade

	// The next launch goes on in the same attempt, with the time that was spent.
	launch = it.launchScorm(t, c.student.token, id)
	if resumed := launch.Attempt.MustGet(); resumed.Id != attempt.Id || resumed.TotalTimeSeconds != 90 {
		t.Errorf("resumed = %+v", resumed)
	}
	_, state := it.openPage(t, launch)
	for key, want := range map[string]string{
		"cmi.core.entry": "resume", "cmi.core.lesson_location": "slide-3", "cmi.suspend_data": "a=1;</script>",
		"cmi.core.total_time": "00:01:30", "cmi.core.lesson_status": "incomplete", "cmi.core.score.raw": "10",
	} {
		if state.Values[key] != want {
			t.Errorf("%s = %q, want %q", key, state.Values[key], want)
		}
	}
	if _, leaked := state.Values["cmi.core.session_time"]; leaked {
		t.Error("the content can read the last session time")
	}

	// LMSSetValue of the result, LMSCommit, LMSFinish.
	passed := scormValues{"cmi.core.lesson_status": "passed", "cmi.core.score.raw": "85", "cmi.core.session_time": "00:05:30"}
	saved = decode[generated.ScormAttempt](t, it.expect(t, http.StatusOK, commitCall(c.student.token, id, attempt.Id, passed)))
	if saved.SuccessStatus != generated.ScormSuccessPassed || saved.Status != generated.ScormAttemptInProgress || !nullableIs(saved.Score, 42.5) {
		t.Errorf("after the result = %+v", saved)
	}
	grade, completed := false, false
	for range 2 {
		switch event := nextEvent(t, events).(type) {
		case scorm.ScormGraded:
			grade = event.Score == 42.5 && event.MaxScore == 50 && event.UserID == c.student.ID && event.CourseID == c.course.Id && event.AttemptID == attempt.Id
		case scorm.ScormCompleted:
			completed = event.UserID == c.student.ID && event.ActivityID == id && event.AttemptID == attempt.Id
		}
	}
	if !grade || !completed {
		t.Errorf("events: grade %t, completion %t", grade, completed)
	}
	finished := decode[generated.ScormAttempt](t, it.expect(t, http.StatusOK, terminateCall(c.student.token, id, attempt.Id, "sco", nil)))
	if finished.Status != generated.ScormAttemptCompleted || finished.CompletedAt.IsNull() || finished.TotalTimeSeconds != 90+330 ||
		finished.CompletionStatus != generated.ScormCompletionCompleted || !nullableIs(finished.ScoreRaw, 85) || !nullableIs(finished.ScoreMax, 100) {
		t.Errorf("finished = %+v", finished)
	}
	assertNoEvent(t, events) // nothing changed for the grade

	for _, late := range []call{commitCall(c.student.token, id, attempt.Id, passed), terminateCall(c.student.token, id, attempt.Id, "sco", passed)} {
		wantCode(t, it.expect(t, http.StatusConflict, late), scorm.CodeAttemptCompleted)
	}
	waitActivityCompleted(t, it, c.student.token, c.course.Id, id)
	eventually(t, "the grade", func() bool {
		m := it.matrix(t, c.teacher.token, c.course.Id)
		item := sourceItem(m, id)
		if item == nil || item.MaxScore != 50 || item.SourceType != generated.GradeSourceScorm || item.Title != "Paket Lab" {
			return false
		}
		cell := cellOf(m, c.student.ID, item.Id)
		return cell != nil && scoreIs(cell.Score, 42.5)
	})
	detail := it.getScorm(t, c.student.token, id)
	if len(detail.Attempts) != 1 || !detail.CanStart || !detail.OpenAttemptId.IsNull() || !nullableIs(detail.FinalScore, 42.5) || detail.AttemptCount != nil ||
		len(detail.ScoStates) != 1 || detail.ScoStates[0].SuccessStatus != generated.ScormSuccessPassed || !nullableIs(detail.ScoStates[0].Score, 42.5) {
		t.Errorf("detail = %+v", detail)
	}
}

func TestIntegrationScorm2004GradebookAndCompletion(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	id := it.newScorm(t, c, scormZip(t, scorm.Version2004, oneSCO), map[string]string{"title": "Paket 2004"}).Activity.Id
	it.requireSubmit(t, c, id)
	grade := func(what string, maxScore, want float64) {
		t.Helper()
		eventually(t, what, func() bool {
			m := it.matrix(t, c.teacher.token, c.course.Id)
			item := sourceItem(m, id)
			if item == nil || item.MaxScore != maxScore {
				return false
			}
			cell := cellOf(m, c.student.ID, item.Id)
			return cell != nil && scoreIs(cell.Score, want)
		})
	}
	eventually(t, "the item of a new package", func() bool {
		item := sourceItem(it.matrix(t, c.teacher.token, c.course.Id), id)
		return item != nil && item.Title == "Paket 2004"
	})

	first := it.playScorm(t, c.student.token, id, scormValues{
		"cmi.score.scaled": "0.9", "cmi.completion_status": "completed", "cmi.success_status": "passed", "cmi.session_time": "PT5M30S", "cmi.exit": "normal",
	})
	if first.Status != generated.ScormAttemptCompleted || first.TotalTimeSeconds != 330 || !nullableIs(first.Score, 90) ||
		!nullableIs(first.ScoreScaled, 0.9) || first.SuccessStatus != generated.ScormSuccessPassed {
		t.Errorf("first attempt = %+v", first)
	}
	waitActivityCompleted(t, it, c.student.token, c.course.Id, id)
	grade("the first grade", 100, 90)
	// Without a scaled score the range of the raw score counts.
	second := it.playScorm(t, c.student.token, id, scormValues{
		"cmi.score.raw": "3", "cmi.score.min": "1", "cmi.score.max": "11", "cmi.completion_status": "completed", "cmi.success_status": "failed",
	})
	if !nullableIs(second.Score, 20) || second.AttemptNumber != 2 {
		t.Errorf("second attempt = %+v", second)
	}
	grade("the highest grade", 100, 90)
	it.patchScorm(t, c, id, map[string]string{"grading_method": "latest"})
	grade("the latest grade", 100, 20)
	it.patchScorm(t, c, id, map[string]string{"grading_method": "average"})
	grade("the average grade", 100, 55)

	// Another maximum moves the attempts and the gradebook together.
	updated := it.patchScorm(t, c, id, map[string]string{"max_score": "10", "title": "Paket 2004 B"})
	if updated.Settings.MaxScore != 10 || updated.Settings.GradingMethod != generated.ScormGradingAverage || updated.AttemptCount == nil || *updated.AttemptCount != 2 {
		t.Errorf("updated = %+v", updated)
	}
	grade("the grade of 10", 10, 5.5)
	if detail := it.getScorm(t, c.student.token, id); !nullableIs(detail.FinalScore, 5.5) || !nullableIs(detail.Attempts[0].Score, 9) {
		t.Errorf("rescaled = %+v", detail.Attempts)
	}

	// The column goes with the activity, and comes back with it.
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: activityPath(id), token: c.teacher.token})
	eventually(t, "the item to go", func() bool { return sourceItem(it.matrix(t, c.teacher.token, c.course.Id), id) == nil })
	it.restore(t, http.StatusNoContent, c.admin.token, generated.TrashEntityActivity, id)
	grade("the restored grade", 10, 5.5)
}

// A passing score of the activity decides in place of the content.
func TestIntegrationScormPassingScore(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	id := it.newScorm(t, c, scormZip(t, scorm.Version2004, oneSCO), map[string]string{"passing_score": "70"}).Activity.Id
	it.requireSubmit(t, c, id)
	events := it.events(scorm.EventScormCompleted)

	attempt := it.playScorm(t, c.student.token, id, scormValues{
		"cmi.score.scaled": "0.6", "cmi.completion_status": "completed", "cmi.success_status": "passed",
	})
	if attempt.SuccessStatus != generated.ScormSuccessFailed || attempt.CompletionStatus != generated.ScormCompletionCompleted {
		t.Errorf("below the passing score = %+v", attempt)
	}
	assertNoEvent(t, events)
	if bad := it.patchPackage(t, c.teacher.token, scormPath(id), map[string]string{"passing_score": "101"}, nil); bad.status != http.StatusBadRequest {
		t.Errorf("passing score above the maximum = %d", bad.status)
	}
	it.patchScorm(t, c, id, map[string]string{"passing_score": "60"})
	if completed, ok := nextEvent(t, events).(scorm.ScormCompleted); !ok || completed.UserID != c.student.ID || completed.AttemptID != attempt.Id {
		t.Errorf("event = %+v", completed)
	}
	assertNoEvent(t, events)
	waitActivityCompleted(t, it, c.student.token, c.course.Id, id)
	if cleared := it.patchScorm(t, c, id, map[string]string{"passing_score": ""}); !cleared.Settings.PassingScore.IsNull() {
		t.Errorf("cleared = %+v", cleared.Settings)
	}
}

func TestIntegrationScormSeveralSCOs(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	id := it.newScorm(t, c, scormZip(t, scorm.Version12,
		`<item identifier="unit"><title>Unit</title>
		   <item identifier="a" identifierref="SCO"><title>A</title><adlcp:masteryscore>80</adlcp:masteryscore></item>
		   <item identifier="b" identifierref="SCO" parameters="?m=b"><title>B</title></item>
		 </item><item identifier="read" identifierref="ASSET"><title>Bacaan</title></item>`), nil).Activity.Id
	detail := it.getScorm(t, c.student.token, id)
	if len(detail.Scos) != 2 || detail.Scos[0].Launchable || len(detail.Scos[0].Items) != 2 || !detail.Scos[0].Items[1].IsSco ||
		detail.Scos[1].IsSco || !detail.Scos[1].Launchable || detail.Package.ScoCount != 2 {
		t.Errorf("items = %+v", detail.Scos)
	}

	launch := it.launchScorm(t, c.student.token, id)
	attemptID := launch.Attempt.MustGet().Id
	if launch.ScoId != "a" {
		t.Errorf("first SCO = %q", launch.ScoId)
	}
	// The manifest holds the score that passes, the LMS compares.
	attempt := decode[generated.ScormAttempt](t, it.expect(t, http.StatusOK, terminateCall(c.student.token, id, attemptID, "a", scormValues{
		"cmi.core.lesson_status": "completed", "cmi.core.score.raw": "90", "cmi.core.session_time": "00:00:10",
	})))
	if attempt.Status != generated.ScormAttemptInProgress || attempt.CompletionStatus != generated.ScormCompletionIncomplete || attempt.SuccessStatus != generated.ScormSuccessUnknown {
		t.Errorf("after one of two = %+v", attempt)
	}
	launch = it.launchScorm(t, c.student.token, id)
	if launch.ScoId != "b" || launch.Href != "index.html?m=b" || launch.Attempt.MustGet().Id != attemptID {
		t.Errorf("next SCO = %+v", launch)
	}
	if _, state := it.openPage(t, launch); state.Values["cmi.core.entry"] != "ab-initio" || state.Values["cmi.core.score.raw"] != "" {
		t.Errorf("the second SCO sees the data of the first: %+v", state.Values)
	}
	// An asset can be opened, but has nothing to report.
	it.launchScorm(t, c.student.token, id, "read")
	for _, bad := range []call{launchScormCall(c.student.token, id, "unit"), launchScormCall(c.student.token, id, "nope"), terminateCall(c.student.token, id, attemptID, "read", nil)} {
		it.expect(t, http.StatusBadRequest, bad)
	}
	attempt = decode[generated.ScormAttempt](t, it.expect(t, http.StatusOK, terminateCall(c.student.token, id, attemptID, "b", scormValues{
		"cmi.core.score.raw": "70", "cmi.core.session_time": "00:00:20",
	})))
	if attempt.Status != generated.ScormAttemptCompleted || attempt.CompletionStatus != generated.ScormCompletionCompleted ||
		attempt.SuccessStatus != generated.ScormSuccessPassed || !nullableIs(attempt.Score, 80) || !attempt.ScoreRaw.IsNull() || attempt.TotalTimeSeconds != 30 {
		t.Errorf("after both = %+v", attempt)
	}
}

func TestIntegrationScormWindowAttemptsAndOwnership(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	classmate := it.enrolStudent(t, c)
	soon := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	id := it.newScorm(t, c, scormZip(t, scorm.Version12, oneSCO), map[string]string{"max_attempts": "2", "open_at": soon}).Activity.Id

	wantCode(t, it.expect(t, http.StatusConflict, launchScormCall(c.student.token, id)), scorm.CodeNotOpen)
	if detail := it.getScorm(t, c.student.token, id); detail.CanStart || detail.IsOpen || !nullableIs(detail.AttemptsLeft, 2) {
		t.Errorf("before it opens = %+v", detail)
	}
	it.launchScorm(t, c.teacher.token, id) // staff can prepare
	it.expect(t, http.StatusForbidden, launchScormCall(c.outsider.token, id))
	it.expect(t, http.StatusUnauthorized, launchScormCall("", id))
	it.patchScorm(t, c, id, map[string]string{"open_at": ""})

	// Many launches at once make one attempt.
	var launched atomic.Int32
	inParallel(t, 8, func() {
		result, err := it.send(t.Context(), launchScormCall(c.student.token, id))
		if err != nil || result.status != http.StatusOK {
			t.Errorf("launch = %d %s, %v", result.status, result.body, err)
			return
		}
		launched.Add(1)
	})
	if n := it.countRows(t, "SELECT count(*) FROM scorm_attempts WHERE activity_id = $1", id); launched.Load() != 8 || n != 1 {
		t.Errorf("%d launches made %d attempts, want 1", launched.Load(), n)
	}
	attemptID := it.getScorm(t, c.student.token, id).OpenAttemptId.MustGet()

	// Nobody else writes into it, whatever their role.
	values := scormValues{"cmi.core.lesson_status": "passed", "cmi.core.score.raw": "100"}
	for _, token := range []string{classmate.token, c.teacher.token, c.outsider.token} {
		it.expect(t, http.StatusForbidden, commitCall(token, id, attemptID, values))
		it.expect(t, http.StatusForbidden, terminateCall(token, id, attemptID, "sco", values))
	}
	it.expect(t, http.StatusUnauthorized, commitCall("", id, attemptID, values))
	it.expect(t, http.StatusNotFound, commitCall(c.student.token, id, uuid.New(), values))
	other := it.newScorm(t, c, scormZip(t, scorm.Version12, oneSCO), nil).Activity.Id
	it.expect(t, http.StatusNotFound, commitCall(c.student.token, other, attemptID, values))
	for name, bad := range map[string]scormValues{
		"identity":   {"cmi.core.student_name": "Orang lain"},
		"total time": {"cmi.core.total_time": "99:00:00"},
		"vocabulary": {"cmi.core.lesson_status": "lulus"},
		"too long":   {"cmi.core.lesson_location": strings.Repeat("x", 4097)},
		"suspend":    {"cmi.suspend_data": strings.Repeat("x", 64<<10+1)},
		"half bad":   {"cmi.core.lesson_location": "tersimpan?", "cmi.unknown": "x"},
	} {
		if rejected := it.expect(t, http.StatusBadRequest, commitCall(c.student.token, id, attemptID, bad)); !strings.Contains(string(rejected.body), `"values"`) {
			t.Errorf("%s: %s", name, rejected.body)
		}
	}
	if n := it.countRows(t, "SELECT count(*) FROM scorm_cmi_entries WHERE attempt_id = $1", attemptID); n != 0 {
		t.Errorf("refused commits left %d entries", n)
	}
	it.expect(t, http.StatusOK, commitCall(c.student.token, id, attemptID, scormValues{"cmi.suspend_data": strings.Repeat("x", 64<<10)}))

	// The package closes: the last changes still get in for a minute.
	it.patchScorm(t, c, id, map[string]string{"close_at": time.Now().Add(-5 * time.Second).UTC().Format(time.RFC3339)})
	wantCode(t, it.expect(t, http.StatusConflict, launchScormCall(c.student.token, id)), scorm.CodeClosed)
	it.expect(t, http.StatusOK, commitCall(c.student.token, id, attemptID, scormValues{"cmi.core.lesson_location": "akhir"}))
	it.patchScorm(t, c, id, map[string]string{"close_at": time.Now().Add(-2 * time.Minute).UTC().Format(time.RFC3339)})
	wantCode(t, it.expect(t, http.StatusConflict, commitCall(c.student.token, id, attemptID, values)), scorm.CodeClosed)
	wantCode(t, it.expect(t, http.StatusConflict, terminateCall(c.student.token, id, attemptID, "sco", values)), scorm.CodeClosed)
	it.patchScorm(t, c, id, map[string]string{"close_at": ""})

	it.playScorm(t, c.student.token, id, values)
	it.playScorm(t, c.student.token, id, values)
	wantCode(t, it.expect(t, http.StatusConflict, launchScormCall(c.student.token, id)), scorm.CodeAttemptsExhausted)
	if detail := it.getScorm(t, c.student.token, id); detail.CanStart || !nullableIs(detail.AttemptsLeft, 0) || len(detail.Attempts) != 2 {
		t.Errorf("after both attempts = %+v", detail)
	}
	it.patchScorm(t, c, id, map[string]string{"max_attempts": ""})
	if third := it.launchScorm(t, c.student.token, id); third.Attempt.MustGet().AttemptNumber != 3 {
		t.Errorf("third attempt = %+v", third.Attempt)
	}
}

func TestIntegrationScormRejectsPackages(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	path := coursePath(c.course.Id, "sections", c.week.Id.String(), "scorm")
	if denied := it.upload(t, c.student.token, path, "a.zip", scormZip(t, scorm.Version12, oneSCO), map[string]string{"title": "X"}); denied.status != http.StatusForbidden {
		t.Errorf("student create = %d %s", denied.status, denied.body)
	}
	before := it.storedFiles(t)
	manifest := func(change func(string) string) []byte {
		body := `<manifest identifier="M" xmlns="http://www.imsglobal.org/xsd/imscp_v1p1" xmlns:adlcp="http://www.adlnet.org/xsd/adlcp_rootv1p2">` +
			`<organizations><organization identifier="O"><item identifier="i" identifierref="R"/></organization></organizations>` +
			`<resources><resource identifier="R" adlcp:scormtype="sco" href="index.html"/></resources></manifest>`
		return pkgziptest.Zip(t, zipEntry{Name: "imsmanifest.xml", Body: change(body)}, zipEntry{Name: "index.html", Body: "x"})
	}
	replace := func(old, with string) func(string) string {
		return func(body string) string { return strings.Replace(body, old, with, 1) }
	}
	for name, tt := range map[string]struct {
		archive []byte
		code    string
	}{
		"traversal":     {scormZip(t, scorm.Version12, oneSCO, zipEntry{Name: "../../evil.html"}), pkgzip.CodeUnsafePath},
		"executable":    {scormZip(t, scorm.Version12, oneSCO, zipEntry{Name: "shell.php", Body: "x"}), pkgzip.CodeForbiddenFile},
		"bomb":          {scormZip(t, scorm.Version12, oneSCO, zipEntry{Name: "bom.txt", Body: strings.Repeat("0", 40<<20)}), pkgzip.CodeExpandsTooMuch},
		"XXE":           {manifest(replace("<manifest", `<!DOCTYPE m [<!ENTITY x SYSTEM "file:///etc/passwd">]><manifest`)), pkgzip.CodeUnsafeXML},
		"no manifest":   {pkgziptest.Zip(t, zipEntry{Name: "index.html", Body: "x"}), pkgzip.CodeManifestMissing},
		"no SCO":        {manifest(replace(`"sco"`, `"asset"`)), pkgzip.CodeNoSCO},
		"missing entry": {manifest(replace(`href="index.html"`, `href="hilang.html"`)), pkgzip.CodeBrokenReference},
		"not SCORM":     {photosynthesis(t), pkgzip.CodeNotSCORM},
		"not a ZIP":     {[]byte("hello"), pkgzip.CodeInvalidZip},
	} {
		rejected := it.upload(t, c.teacher.token, path, "a.zip", tt.archive, map[string]string{"title": "T"})
		if rejected.status != http.StatusBadRequest || dbErrCode(t, rejected) != tt.code || !strings.Contains(string(rejected.body), `"file"`) {
			t.Errorf("%s = %d %s, want code %s on the field file", name, rejected.status, rejected.body, tt.code)
		}
	}
	for name, fields := range map[string]map[string]string{
		"title": {}, "max_score": {"title": "T", "max_score": "banyak"}, "max_attempts": {"title": "T", "max_attempts": "1.5"},
		"passing_score": {"title": "T", "max_score": "10", "passing_score": "11"}, "open_at": {"title": "T", "open_at": "besok"},
		"grading_method": {"title": "T", "grading_method": "first"}, "is_visible": {"title": "T", "is_visible": "ya"},
	} {
		// The uploads above used up what the teacher may send in a minute.
		rejected := it.upload(t, c.admin.token, path, "a.zip", scormZip(t, scorm.Version12, oneSCO), fields)
		if rejected.status != http.StatusBadRequest || !strings.Contains(string(rejected.body), `"`+name+`"`) {
			t.Errorf("bad %s = %d %s", name, rejected.status, rejected.body)
		}
	}
	if after := it.storedFiles(t); after != before {
		t.Errorf("rejected uploads left %d files", after-before)
	}
	if ids := it.listActivities(t, c.teacher.token, c.course.Id); len(ids) != 0 {
		t.Errorf("rejected uploads left activities %v", ids)
	}
}

func TestIntegrationScormReplacementReportAndTrash(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	classmate := it.enrolStudent(t, c)
	if _, err := it.pool.Exec(t.Context(), "UPDATE users SET first_name = '=cmd()', last_name = '' WHERE id = $1", classmate.ID); err != nil {
		t.Fatalf("rename: %v", err)
	}
	before := it.storedFiles(t)
	created := it.newScorm(t, c, scormZip(t, scorm.Version12, oneSCO), map[string]string{"title": "=Paket"})
	id := created.Activity.Id
	if keys := it.packageKeys(t, id); len(keys) != 4 || it.storedFiles(t) != before+4 {
		t.Errorf("reported keys = %v, want 4", keys)
	}
	it.playScorm(t, c.student.token, id, scormValues{"cmi.core.lesson_status": "passed", "cmi.core.score.raw": "80", "cmi.core.session_time": "01:00:05"})
	it.playScorm(t, c.student.token, id, scormValues{"cmi.core.lesson_status": "failed", "cmi.core.score.raw": "40"})
	launch := it.launchScorm(t, classmate.token, id)
	attemptID := launch.Attempt.MustGet().Id
	it.expect(t, http.StatusOK, commitCall(classmate.token, id, attemptID, scormValues{"cmi.suspend_data": "lama"}))

	list := func(query string) generated.ScormAttemptPage {
		t.Helper()
		return decode[generated.ScormAttemptPage](t, it.expect(t, http.StatusOK, call{
			method: http.MethodGet, path: scormPath(id, "attempts") + query, token: c.teacher.token,
		}))
	}
	report := list("")
	if report.Total != 3 || len(report.Items) != 3 || report.Stats.ParticipantCount != 2 || report.Stats.CompletedCount != 1 {
		t.Fatalf("report = %+v", report)
	}
	if open := report.Items[0]; open.Attempt.Id != attemptID || !open.FinalScore.IsNull() || open.Participant.UserId != classmate.ID {
		t.Errorf("the attempt used last = %+v", open)
	}
	// The grade is over all attempts, also those on another page of the report.
	if page := list("?limit=1&offset=1"); len(page.Items) != 1 || !nullableIs(page.Items[0].Attempt.Score, 40) || !nullableIs(page.Items[0].FinalScore, 80) ||
		page.Items[0].Attempt.SuccessStatus != generated.ScormSuccessFailed || page.Items[0].Participant.Email == nil {
		t.Errorf("second page = %+v", page)
	}
	it.expect(t, http.StatusBadRequest, call{method: http.MethodGet, path: scormPath(id, "attempts") + "?limit=101", token: c.teacher.token})
	export := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: scormPath(id, "export"), token: c.teacher.token})
	content := string(export.body)
	for _, want := range []string{"\xef\xbb\xbfFull name,Email,Attempt,Status", "\n'=cmd(),", c.student.Email, ",1:00:05,3605,", "Final grade (highest)"} {
		if !strings.Contains(content, want) {
			t.Errorf("the CSV lacks %q:\n%s", want, content)
		}
	}
	if strings.Count(content, "\n") != 4 || export.header.Get("Cache-Control") != "private, no-store" ||
		!strings.Contains(export.header.Get("Content-Disposition"), ".csv") {
		t.Errorf("export = %v\n%s", export.header, content)
	}
	for _, rest := range []string{"attempts", "export"} {
		it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: scormPath(id, rest), token: c.student.token})
	}

	// A new revision keeps what attempts under way hold for the same SCO.
	if denied := it.patchPackage(t, c.student.token, scormPath(id), map[string]string{"title": "X"}, nil); denied.status != http.StatusForbidden {
		t.Errorf("student update = %d %s", denied.status, denied.body)
	}
	replaced := it.patchPackage(t, c.teacher.token, scormPath(id), nil, scormZip(t, scorm.Version12, oneSCO, zipEntry{Name: "baru.css", Body: "p{}"}))
	if replaced.status != http.StatusOK {
		t.Fatalf("replace = %d %s", replaced.status, replaced.body)
	}
	second := decode[generated.ScormDetail](t, replaced)
	if second.Package.RevisionId == created.Package.RevisionId || second.Activity.Title != "=Paket" || it.storedFiles(t) != before+5 {
		t.Errorf("replaced = %+v, files %d, want %d", second.Package, it.storedFiles(t), before+5)
	}
	if keys := it.packageKeys(t, id); len(keys) != 5 || !strings.Contains(keys[0], second.Package.RevisionId.String()) {
		t.Errorf("reported keys = %v, want the 5 of the new revision", keys)
	}
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: launch.BasePath + "index.html"})
	launch = it.launchScorm(t, classmate.token, id)
	if _, state := it.openPage(t, launch); launch.Attempt.MustGet().Id != attemptID || state.Values["cmi.suspend_data"] != "lama" {
		t.Errorf("after a new revision = %+v", state.Values)
	}
	// Another version of SCORM starts afresh, but finished attempts stay.
	if replaced = it.patchPackage(t, c.teacher.token, scormPath(id), nil, scormZip(t, scorm.Version2004, oneSCO)); replaced.status != http.StatusOK {
		t.Fatalf("replace = %d %s", replaced.status, replaced.body)
	}
	launch = it.launchScorm(t, classmate.token, id)
	if _, state := it.openPage(t, launch); state.Version != "2004" || state.Values["cmi.suspend_data"] != "" || state.Values["cmi.entry"] != "ab-initio" {
		t.Errorf("after another version = %+v", state)
	}
	if detail := it.getScorm(t, c.student.token, id); len(detail.Attempts) != 2 || !nullableIs(detail.FinalScore, 80) {
		t.Errorf("finished attempts = %+v", detail.Attempts)
	}
	files := it.storedFiles(t)
	bad := it.patchPackage(t, c.teacher.token, scormPath(id), map[string]string{"title": "Rusak"}, photosynthesis(t))
	if bad.status != http.StatusBadRequest || dbErrCode(t, bad) != pkgzip.CodeNotSCORM || it.storedFiles(t) != files {
		t.Errorf("bad replacement = %d %s", bad.status, bad.body)
	}

	// A section with the package stays; in the recycle bin nothing is served.
	section := call{method: http.MethodDelete, path: coursePath(c.course.Id, "sections", c.week.Id.String()), token: c.teacher.token}
	wantCode(t, it.expect(t, http.StatusConflict, section), course.CodeSectionNotEmpty)
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: activityPath(id), token: c.teacher.token})
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: launch.BasePath + "index.html"})
	it.expect(t, http.StatusNotFound, commitCall(classmate.token, id, attemptID, scormValues{"cmi.location": "x"}))
	if keys := it.packageKeys(t, id); len(keys) != 4 {
		t.Errorf("reported keys in the recycle bin = %v, want 4", keys)
	}
	trashed := decode[generated.TrashList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: "/api/v1/admin/trash?type=activity&q=" + url.QueryEscape("=Paket"), token: c.admin.token,
	}))
	index := slices.IndexFunc(trashed.Items, func(item generated.TrashItem) bool { return item.Id == id })
	if want := decode[generated.ScormDetail](t, replaced).Package.TotalExtractedBytes; index < 0 || trashed.Items[index].EstimatedBytes != want {
		t.Errorf("recycle bin = %+v, want %d bytes", trashed.Items, want)
	}
	it.restore(t, http.StatusNoContent, c.admin.token, generated.TrashEntityActivity, id)
	it.expect(t, http.StatusOK, call{method: http.MethodGet, path: launch.BasePath + "index.html"})

	// Purging deletes the rows and the files.
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: activityPath(id), token: c.teacher.token})
	it.expect(t, http.StatusOK, call{method: http.MethodDelete, path: "/api/v1/admin/trash/activity/" + id.String(), token: c.admin.token})
	if after := it.storedFiles(t); after != before {
		t.Errorf("stored files after the purge = %d, want %d", after, before)
	}
	for _, table := range []string{"scorm_packages", "scorm_attempts"} {
		if rows := it.countRows(t, fmt.Sprintf("SELECT count(*) FROM %s WHERE activity_id = $1", table), id); rows != 0 {
			t.Errorf("%s after the purge = %d rows", table, rows)
		}
	}
	it.expect(t, http.StatusNoContent, section)
}

func TestIntegrationScormCommitRateLimit(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	id := it.newScorm(t, c, scormZip(t, scorm.Version12, oneSCO), nil).Activity.Id
	attemptID := it.launchScorm(t, c.student.token, id).Attempt.MustGet().Id
	commit := commitCall(c.student.token, id, attemptID, scormValues{"cmi.core.lesson_location": "1"})
	for range it.limits.ScormCommit.Limit {
		it.expect(t, http.StatusOK, commit)
	}
	wantRateLimited(t, it.expect(t, http.StatusTooManyRequests, commit))
}
