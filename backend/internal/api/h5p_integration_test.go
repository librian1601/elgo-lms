package api

// Integration tests for M7-03 Wave 4C: H5P packages, from the upload over the
// player on the isolated /pkg route to results, completion, the report, the
// recycle bin and the orphan cleanup.

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/course"
	"github.com/librian1601/elgo-lms/backend/internal/modules/h5p"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgserve"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip/pkgziptest"
)

const h5pContent = `{"soal":"</script><script>alert(1)</script>"}`

func h5pLibrary(name string, dependencies ...string) []zipEntry {
	needed := make([]string, len(dependencies))
	for i, dependency := range dependencies {
		needed[i] = fmt.Sprintf(`{"machineName":%q,"majorVersion":1,"minorVersion":0}`, dependency)
	}
	return []zipEntry{
		{Name: name + "-1.0/library.json", Body: fmt.Sprintf(
			`{"machineName":%q,"majorVersion":1,"minorVersion":0,"patchVersion":2,"preloadedJs":[{"path":"a.js"}],"preloadedCss":[{"path":"a.css"}],"preloadedDependencies":[%s]}`,
			name, strings.Join(needed, ","))},
		{Name: name + "-1.0/a.js", Body: "register('" + name + "')"}, {Name: name + "-1.0/a.css", Body: "p{}"},
		{Name: name + "-1.0/language/id.json", Body: "{}"},
	}
}

func h5pManifest(title string) string {
	return `{"title":"` + title + `","language":"id","mainLibrary":"H5P.Quiz","embedTypes":["div"],"license":"U",` +
		`"preloadedDependencies":[{"machineName":"H5P.Quiz","majorVersion":"1","minorVersion":"0"},{"machineName":"H5P.Button","majorVersion":1,"minorVersion":0}]}`
}

// h5pZip builds a package with 8 files that are kept: the content, an image and
// two libraries.
func h5pZip(t *testing.T, extra ...zipEntry) []byte {
	t.Helper()
	return pkgziptest.Zip(t, slices.Concat([]zipEntry{
		{Name: "h5p.json", Body: h5pManifest("Kuis Sel")}, {Name: "content/content.json", Body: h5pContent},
		{Name: "content/images/sel hewan.png", Body: "png"},
	}, h5pLibrary("H5P.Quiz", "H5P.Button"), h5pLibrary("H5P.Button"), extra)...)
}

func h5pPath(activityID uuid.UUID, rest ...string) string {
	return "/api/v1/h5p/" + activityID.String() + strings.Join(append([]string{""}, rest...), "/")
}

func (it *integration) newH5p(t *testing.T, c classroom, fields map[string]string) generated.H5pDetail {
	t.Helper()
	form := map[string]string{"title": "Kuis Interaktif"}
	for name, value := range fields {
		form[name] = value
	}
	created := it.upload(t, c.teacher.token, coursePath(c.course.Id, "sections", c.week.Id.String(), "h5p"), "kuis.h5p", h5pZip(t), form)
	if created.status != http.StatusCreated {
		t.Fatalf("create = %d %s", created.status, created.body)
	}
	return decode[generated.H5pDetail](t, created)
}

func (it *integration) getH5p(t *testing.T, token string, id uuid.UUID) generated.H5pDetail {
	t.Helper()
	return decode[generated.H5pDetail](t, it.expect(t, http.StatusOK, call{method: http.MethodGet, path: h5pPath(id), token: token}))
}

func (it *integration) patchH5p(t *testing.T, c classroom, id uuid.UUID, fields map[string]string) {
	t.Helper()
	updated := it.patchPackage(t, c.teacher.token, h5pPath(id), fields, nil)
	if updated.status != http.StatusOK {
		t.Fatalf("update = %d %s", updated.status, updated.body)
	}
}

func launchH5pCall(token string, id uuid.UUID) call {
	return call{method: http.MethodPost, path: h5pPath(id, "launch"), token: token}
}

func (it *integration) launchH5p(t *testing.T, token string, id uuid.UUID) generated.H5pLaunch {
	t.Helper()
	return decode[generated.H5pLaunch](t, it.expect(t, http.StatusOK, launchH5pCall(token, id)))
}

func statementsCall(token string, id uuid.UUID, session string, statements ...generated.H5pStatement) call {
	return call{
		method: http.MethodPost, path: h5pPath(id, "statements"), token: token,
		body: generated.RecordH5pStatementsRequest{Session: session, Statements: statements},
	}
}

func (it *integration) report(t *testing.T, token string, id uuid.UUID, session string, statements ...generated.H5pStatement) generated.H5pResult {
	t.Helper()
	return decode[generated.H5pResult](t, it.expect(t, http.StatusOK, statementsCall(token, id, session, statements...)))
}

func h5pStatement(sequence int32, verb string, root bool) generated.H5pStatement {
	return generated.H5pStatement{Sequence: sequence, Verb: verb, IsRoot: root}
}

func h5pScored(statement generated.H5pStatement, raw, highest float64, success bool, duration string) generated.H5pStatement {
	statement.Result = &generated.H5pStatementResult{
		Completion: refOf(true), Success: &success, Duration: &duration,
		Score: &generated.H5pStatementScore{Raw: &raw, Min: refOf(0.0), Max: &highest, Scaled: refOf(raw / highest)},
	}
	return statement
}

func (it *integration) requireView(t *testing.T, c classroom, activityID uuid.UUID) {
	t.Helper()
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: coursePath(c.course.Id), token: c.teacher.token,
		body: generated.UpdateCourseRequest{CompletionEnabled: refOf(true)},
	})
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: completionRulePath(activityID), token: c.teacher.token,
		body: generated.SetActivityCompletionRuleRequest{Mode: generated.CompletionRuleModeAuto, RequireView: refOf(true)},
	})
}

var h5pInitElement = regexp.MustCompile(`<script type="application/json" id="__elgo_h5p_init">([^<]*)</script>\s*<script src="([^"]*)"></script>`)

func TestIntegrationH5pPlayerIsIsolated(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	created := it.newH5p(t, c, map[string]string{"summary": "Latihan"})
	id := created.Activity.Id
	if p := created.Package; created.Activity.Kind != generated.ActivityKindH5p || p.Title != "Kuis Sel" || p.MainLibrary != "H5P.Quiz" ||
		p.MainLibraryVersion != "1.0.2" || p.FileCount != 8 || p.Filename != "kuis.h5p" || created.ResultCount == nil || *created.ResultCount != 0 {
		t.Errorf("created = %+v", created)
	}

	launch := it.launchH5p(t, c.student.token, id)
	if launch.Mode != generated.H5pModeNormal || launch.RevisionId != created.Package.RevisionId || launch.Href != "index.html" ||
		launch.BasePath != "/pkg/"+launch.Token+"/" || len(launch.Nonce) < 20 ||
		time.Until(launch.ExpiresAt) > pkgserve.TokenTTL || time.Until(launch.ExpiresAt) < pkgserve.TokenTTL-time.Minute {
		t.Errorf("launch = %+v", launch)
	}
	page := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: launch.BasePath + launch.Href, origin: "null"})
	host := strings.TrimPrefix(it.server.URL, "http://")
	policy := page.header.Get("Content-Security-Policy")
	for _, directive := range []string{
		"default-src 'self';", "sandbox allow-scripts allow-forms;", "connect-src " + host + launch.BasePath + ";",
		"object-src 'none';", "form-action 'none';", "frame-ancestors 'self'",
	} {
		if !strings.Contains(policy, directive) {
			t.Errorf("Content-Security-Policy %q lacks %q", policy, directive)
		}
	}
	if strings.Contains(policy, "allow-same-origin") || page.header.Get("X-Content-Type-Options") != "nosniff" ||
		page.header.Get("Referrer-Policy") != "no-referrer" || page.header.Get("Cache-Control") != "no-store" ||
		page.header.Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("headers = %v", page.header)
	}

	found := h5pInitElement.FindSubmatch(page.body)
	if found == nil || string(found[2]) != launch.BasePath+"__elgo_h5p_bridge.js" {
		t.Fatalf("no player in the page:\n%s", page.body)
	}
	var state struct {
		Nonce       string
		Integration struct {
			Contents map[string]struct{ JSONContent, Library, Title string }
		}
	}
	if err := json.Unmarshal(found[1], &state); err != nil {
		t.Fatalf("state: %v", err)
	}
	if shown := state.Integration.Contents["cid-1"]; state.Nonce != launch.Nonce || shown.JSONContent != h5pContent ||
		shown.Library != "H5P.Quiz 1.0" || shown.Title != "Kuis Sel" {
		t.Errorf("state = %+v", state)
	}
	text := string(page.body)
	if strings.Contains(text, "alert(1)</script>") || strings.Contains(text, c.student.Email) || strings.Contains(text, c.student.ID.String()) {
		t.Errorf("the page lets something out:\n%s", text)
	}
	// A library runs after the core and after the library it needs.
	order := []string{"__elgo_h5p/js/jquery.js", "__elgo_h5p/js/h5p.js", "H5P.Button-1.0/a.js", "H5P.Quiz-1.0/a.js"}
	at := -1
	for _, name := range order {
		next := strings.Index(text, `<script src="`+launch.BasePath+name+`">`)
		if next <= at {
			t.Errorf("%s is loaded at %d, after %d", name, next, at)
		}
		at = next
	}

	for name, want := range map[string]struct{ contentType, content string }{
		"__elgo_h5p_bridge.js":             {"text/javascript; charset=utf-8", "postMessage"},
		"__elgo_h5p/js/h5p.js":             {"text/javascript; charset=utf-8", "H5P.init"},
		"__elgo_h5p/styles/h5p.css":        {"text/css; charset=utf-8", ".h5p-content"},
		"H5P.Quiz-1.0/a.js":                {"text/javascript; charset=utf-8", "register('H5P.Quiz')"},
		"H5P.Quiz-1.0/library.json":        {"application/json; charset=utf-8", "H5P.Quiz"},
		"content/images/sel%20hewan.png":   {"image/png", "png"},
		"__elgo_h5p/fonts/h5p-theme.woff2": {"font/woff2", ""},
		"__elgo_h5p/images/throbber.gif":   {"image/gif", "GIF8"},
	} {
		file := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: launch.BasePath + name, origin: "null"})
		if file.header.Get("Content-Type") != want.contentType || !strings.Contains(string(file.body), want.content) ||
			file.header.Get("Access-Control-Allow-Origin") != "*" || file.header.Get("X-Content-Type-Options") != "nosniff" ||
			!strings.Contains(file.header.Get("Content-Security-Policy"), "connect-src 'none'") {
			t.Errorf("%s = %.60q %v", name, file.body, file.header)
		}
	}
	for _, name := range []string{"h5p.json", "H5P.Quiz-1.0/language/id.json", "__elgo_h5p/js/none.js", "__elgo_scorm_api.js", "", "content/"} {
		it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: launch.BasePath + name})
	}

	// Neither another token nor an old one opens anything, the player included.
	signer, err := pkgserve.NewSigner(integrationSecret)
	if err != nil {
		t.Fatalf("NewSigner: %v", err)
	}
	claims := pkgserve.Claims{Kind: h5p.KindH5p, ActivityID: id, RevisionID: launch.RevisionId, UserID: c.student.ID, ExpiresAt: time.Now().Add(-time.Second)}
	expired, err := signer.Sign(claims)
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}
	for _, token := range []string{expired, launch.Token[1:], launch.Token[:len(launch.Token)-4] + "AAAA"} {
		for _, name := range []string{"index.html", "__elgo_h5p_bridge.js", "__elgo_h5p/js/h5p.js", "content/content.json"} {
			denied := it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: "/pkg/" + token + "/" + name})
			if !strings.Contains(denied.header.Get("Content-Security-Policy"), "connect-src 'none'") || strings.Contains(string(denied.body), "nonce") {
				t.Errorf("refusal = %q %v", denied.body, denied.header)
			}
		}
	}
	// A token for another activity does not open this one.
	claims.ActivityID, claims.ExpiresAt = newImscp(t, it, c).Activity.Id, time.Now().Add(time.Hour)
	foreign, err := signer.Sign(claims)
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: "/pkg/" + foreign + "/index.html"})

	if browse := it.launchH5p(t, c.teacher.token, id); browse.Mode != generated.H5pModeBrowse {
		t.Errorf("launch of the teacher = %+v", browse)
	}
}

func TestIntegrationH5pResultsAndCompletion(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	classmate := it.enrolStudent(t, c)
	id := it.newH5p(t, c, nil).Activity.Id
	it.requireSubmit(t, c, id)
	completed, launched := it.events(h5p.EventH5pCompleted), it.events(h5p.EventH5pLaunched)

	if detail := it.getH5p(t, c.student.token, id); !detail.CanStart || !detail.Result.IsNull() || detail.ResultCount != nil {
		t.Errorf("before anything = %+v", detail)
	}
	session := it.launchH5p(t, c.student.token, id).Nonce
	if event, ok := nextEvent(t, launched).(h5p.H5pLaunched); !ok || event.UserID != c.student.ID || event.ActivityID != id || event.CourseID != c.course.Id {
		t.Errorf("launched = %+v", event)
	}

	// Right answers to parts of the content do not complete it.
	result := it.report(t, c.student.token, id, session,
		h5pStatement(1, "http://adlnet.gov/expapi/verbs/attempted", true),
		h5pScored(h5pStatement(2, "answered", false), 1, 1, true, "PT4S"))
	if result.Status != generated.H5pStatusInProgress || result.Completed || !result.ScoreRaw.IsNull() || result.StatementCount != 2 || !nullableIs(result.LastVerb, "answered") {
		t.Errorf("after an answer = %+v", result)
	}
	assertNoEvent(t, completed)

	final := h5pScored(h5pStatement(3, "completed", true), 7, 10, true, "PT1M12.4S")
	result = it.report(t, c.student.token, id, session, final)
	if result.Status != generated.H5pStatusPassed || !result.Completed || !nullableIs(result.Success, true) || !nullableIs(result.ScoreRaw, 7) ||
		!nullableIs(result.ScoreMin, 0) || !nullableIs(result.ScoreMax, 10) || !nullableIs(result.ScoreScaled, 0.7) ||
		result.DurationSeconds != 72 || result.StatementCount != 3 || result.CompletedAt.IsNull() {
		t.Errorf("after completing = %+v", result)
	}
	if event, ok := nextEvent(t, completed).(h5p.H5pCompleted); !ok || event.UserID != c.student.ID || event.ActivityID != id || event.CourseID != c.course.Id {
		t.Errorf("completed = %+v", event)
	}
	waitActivityCompleted(t, it, c.student.token, c.course.Id, id)

	// Sent again after a lost response, also many times at once.
	inParallel(t, 6, func() {
		again, err := it.send(t.Context(), statementsCall(c.student.token, id, session, final))
		if err != nil || again.status != http.StatusOK {
			t.Errorf("repeat = %d %s, %v", again.status, again.body, err)
		}
	})
	assertNoEvent(t, completed)
	if after := it.getH5p(t, c.student.token, id).Result.MustGet(); after.StatementCount != 3 || after.DurationSeconds != 72 {
		t.Errorf("after repeats = %+v", after)
	}

	// A worse second session adds its time and changes nothing else.
	second := it.launchH5p(t, c.student.token, id).Nonce
	result = it.report(t, c.student.token, id, second, h5pScored(h5pStatement(1, "completed", true), 2, 10, false, "PT30S"))
	if result.Status != generated.H5pStatusPassed || !nullableIs(result.ScoreRaw, 7) || result.DurationSeconds != 102 || !result.Completed {
		t.Errorf("after a worse session = %+v", result)
	}
	nextEvent(t, completed)

	// Everybody has a result of their own, and only participants have one.
	if other := it.getH5p(t, classmate.token, id); !other.Result.IsNull() {
		t.Errorf("the classmate sees %+v", other.Result)
	}
	failed := it.report(t, classmate.token, id, "NONCE-OF-A-CLASSMATE", h5pStatement(1, "failed", true))
	if failed.Status != generated.H5pStatusFailed || failed.Completed {
		t.Errorf("result of the classmate = %+v", failed)
	}
	assertNoEvent(t, completed)
	if own := it.getH5p(t, c.student.token, id).Result.MustGet(); own.Status != generated.H5pStatusPassed {
		t.Errorf("the classmate changed %+v", own)
	}
	for _, token := range []string{c.teacher.token, c.outsider.token} {
		it.expect(t, http.StatusForbidden, statementsCall(token, id, session, final))
	}
	it.expect(t, http.StatusForbidden, launchH5pCall(c.outsider.token, id))
	it.expect(t, http.StatusUnauthorized, statementsCall("", id, session, final))
	it.expect(t, http.StatusUnauthorized, launchH5pCall("", id))
	it.expect(t, http.StatusNotFound, statementsCall(c.student.token, newImscp(t, it, c).Activity.Id, session, final))
	if n := it.countRows(t, "SELECT count(*) FROM h5p_results WHERE activity_id = $1", id); n != 2 {
		t.Errorf("%d results, want 2", n)
	}

	for name, tt := range map[string]struct {
		statement generated.H5pStatement
		field     string
	}{
		"verb":     {h5pStatement(9, "http://adlnet.gov/expapi/verbs/voided", true), "statements[0].verb"},
		"sequence": {h5pStatement(0, "answered", true), "statements[0].sequence"},
		"score":    {h5pScored(h5pStatement(9, "answered", true), 11, 10, true, "PT1S"), "statements[0].result.score"},
		"duration": {h5pScored(h5pStatement(9, "answered", true), 1, 10, true, "00:01"), "statements[0].result.duration"},
	} {
		if rejected := it.expect(t, http.StatusBadRequest, statementsCall(c.student.token, id, session, tt.statement)); !strings.Contains(string(rejected.body), tt.field) {
			t.Errorf("%s: %s", name, rejected.body)
		}
	}
	it.expect(t, http.StatusBadRequest, statementsCall(c.student.token, id, "x", final))
	it.expect(t, http.StatusBadRequest, statementsCall(c.student.token, id, session))
}

func TestIntegrationH5pViewRuleAndWindow(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	soon := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	id := it.newH5p(t, c, map[string]string{"open_at": soon}).Activity.Id
	it.requireView(t, c, id)

	wantCode(t, it.expect(t, http.StatusConflict, launchH5pCall(c.student.token, id)), h5p.CodeNotOpen)
	answer := h5pStatement(1, "answered", true)
	wantCode(t, it.expect(t, http.StatusConflict, statementsCall(c.student.token, id, "NONCE123", answer)), h5p.CodeNotOpen)
	if detail := it.getH5p(t, c.student.token, id); detail.CanStart || detail.IsOpen || detail.OpenAt.IsNull() {
		t.Errorf("before it opens = %+v", detail)
	}
	it.launchH5p(t, c.teacher.token, id) // staff can prepare

	it.patchH5p(t, c, id, map[string]string{"open_at": ""})
	it.launchH5p(t, c.student.token, id)
	waitActivityCompleted(t, it, c.student.token, c.course.Id, id)

	// The activity closes: the last statements still get in for a minute.
	it.patchH5p(t, c, id, map[string]string{"close_at": time.Now().Add(-5 * time.Second).UTC().Format(time.RFC3339)})
	wantCode(t, it.expect(t, http.StatusConflict, launchH5pCall(c.student.token, id)), h5p.CodeClosed)
	it.report(t, c.student.token, id, "NONCE123", answer)
	it.patchH5p(t, c, id, map[string]string{"close_at": time.Now().Add(-2 * time.Minute).UTC().Format(time.RFC3339)})
	wantCode(t, it.expect(t, http.StatusConflict, statementsCall(c.student.token, id, "NONCE123", h5pStatement(2, "completed", true))), h5p.CodeClosed)
	if detail := it.getH5p(t, c.student.token, id); detail.CanStart || detail.Result.MustGet().Completed {
		t.Errorf("after it closed = %+v", detail)
	}
}

func TestIntegrationH5pRejectsPackages(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	path := coursePath(c.course.Id, "sections", c.week.Id.String(), "h5p")
	if denied := it.upload(t, c.student.token, path, "a.h5p", h5pZip(t), map[string]string{"title": "X"}); denied.status != http.StatusForbidden {
		t.Errorf("student create = %d %s", denied.status, denied.body)
	}
	before := it.storedFiles(t)
	made := func(manifest, content string, libraries ...[]zipEntry) []byte {
		return pkgziptest.Zip(t, slices.Concat([]zipEntry{{Name: "h5p.json", Body: manifest}, {Name: "content/content.json", Body: content}}, slices.Concat(libraries...))...)
	}
	for name, tt := range map[string]struct {
		filename string
		archive  []byte
		code     string
	}{
		"traversal":       {"a.h5p", h5pZip(t, zipEntry{Name: "../../evil.js"}), pkgzip.CodeUnsafePath},
		"link":            {"a.h5p", h5pZip(t, zipEntry{Name: "content/link", Body: "/etc/passwd", Mode: fs.ModeSymlink | 0o777}), pkgzip.CodeUnsafeEntry},
		"executable":      {"a.h5p", h5pZip(t, zipEntry{Name: "H5P.Quiz-1.0/shell.php", Body: "x"}), pkgzip.CodeForbiddenFile},
		"bomb":            {"a.h5p", h5pZip(t, zipEntry{Name: "content/bom.txt", Body: strings.Repeat("0", 40<<20)}), pkgzip.CodeExpandsTooMuch},
		"not H5P":         {"a.h5p", photosynthesis(t), pkgzip.CodeNotH5P},
		"not a ZIP":       {"a.h5p", []byte("hello"), pkgzip.CodeInvalidZip},
		"other extension": {"a.zip", h5pZip(t), pkgzip.CodeNotH5P},
		"broken manifest": {"a.h5p", made("{", "{}"), pkgzip.CodeH5PInvalid},
		"broken content":  {"a.h5p", made(h5pManifest("T"), "{", h5pLibrary("H5P.Quiz"), h5pLibrary("H5P.Button")), pkgzip.CodeH5PInvalid},
		"no library":      {"a.h5p", made(h5pManifest("T"), "{}", h5pLibrary("H5P.Quiz")), pkgzip.CodeLibraryMissing},
		"circle":          {"a.h5p", made(h5pManifest("T"), "{}", h5pLibrary("H5P.Quiz", "H5P.Button"), h5pLibrary("H5P.Button", "H5P.Quiz")), pkgzip.CodeLibraryCycle},
	} {
		rejected := it.upload(t, c.teacher.token, path, tt.filename, tt.archive, map[string]string{"title": "T"})
		if rejected.status != http.StatusBadRequest || dbErrCode(t, rejected) != tt.code || !strings.Contains(string(rejected.body), `"file"`) {
			t.Errorf("%s = %d %s, want code %s on the field file", name, rejected.status, rejected.body, tt.code)
		}
	}
	for name, fields := range map[string]map[string]string{
		"title": {}, "open_at": {"title": "T", "open_at": "besok"}, "is_visible": {"title": "T", "is_visible": "ya"},
		"close_at": {"title": "T", "open_at": "2027-01-02T00:00:00Z", "close_at": "2027-01-01T00:00:00Z"},
	} {
		// The uploads above used up most of what the teacher may send in a minute.
		rejected := it.upload(t, c.admin.token, path, "a.h5p", h5pZip(t), fields)
		if rejected.status != http.StatusBadRequest || !strings.Contains(string(rejected.body), `"`+name+`"`) {
			t.Errorf("bad %s = %d %s", name, rejected.status, rejected.body)
		}
	}
	// The limit of the course comes before the 25 MiB of the module.
	if _, err := it.pool.Exec(t.Context(), "UPDATE courses SET max_upload_bytes = 1048576 WHERE id = $1", c.course.Id); err != nil {
		t.Fatalf("limit: %v", err)
	}
	noise := make([]byte, 0, 2<<20)
	for i := range 2 << 20 {
		noise = append(noise, byte(i*i>>7^i*31>>3))
	}
	large := it.upload(t, c.admin.token, path, "a.h5p", append(h5pZip(t), noise...), map[string]string{"title": "T"})
	if large.status != http.StatusBadRequest || dbErrCode(t, large) != pkgzip.CodeTooLarge {
		t.Errorf("above the limit of the course = %d %s", large.status, large.body)
	}
	if after := it.storedFiles(t); after != before {
		t.Errorf("rejected uploads left %d files", after-before)
	}
	if ids := it.listActivities(t, c.teacher.token, c.course.Id); len(ids) != 0 {
		t.Errorf("rejected uploads left activities %v", ids)
	}
}

func TestIntegrationH5pReplacementReportAndTrash(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	classmate := it.enrolStudent(t, c)
	if _, err := it.pool.Exec(t.Context(), "UPDATE users SET first_name = '=cmd()', last_name = '' WHERE id = $1", classmate.ID); err != nil {
		t.Fatalf("rename: %v", err)
	}
	before := it.storedFiles(t)
	created := it.newH5p(t, c, map[string]string{"title": "=Kuis"})
	id := created.Activity.Id
	if keys := it.packageKeys(t, id); len(keys) != 8 || it.storedFiles(t) != before+8 {
		t.Errorf("reported keys = %v, want 8", keys)
	}
	launch := it.launchH5p(t, c.student.token, id)
	it.report(t, c.student.token, id, launch.Nonce, h5pScored(h5pStatement(1, "completed", true), 8, 10, true, "PT65S"))
	it.report(t, classmate.token, id, "NONCE-OF-A-CLASSMATE", h5pStatement(1, "attempted", true))

	list := func(query string) generated.H5pResultPage {
		t.Helper()
		return decode[generated.H5pResultPage](t, it.expect(t, http.StatusOK, call{
			method: http.MethodGet, path: h5pPath(id, "results") + query, token: c.teacher.token,
		}))
	}
	report := list("")
	if report.Total != 2 || len(report.Items) != 2 || report.Stats.ParticipantCount != 2 || report.Stats.CompletedCount != 1 || report.Stats.PassedCount != 1 {
		t.Fatalf("report = %+v", report)
	}
	if latest := report.Items[0]; latest.Participant.UserId != classmate.ID || latest.Result.Status != generated.H5pStatusInProgress {
		t.Errorf("the result that changed last = %+v", latest)
	}
	if page := list("?limit=1&offset=1"); len(page.Items) != 1 || page.Items[0].Participant.UserId != c.student.ID ||
		!nullableIs(page.Items[0].Result.ScoreRaw, 8) || page.Items[0].Participant.Email == nil || page.Total != 2 {
		t.Errorf("second page = %+v", page)
	}
	it.expect(t, http.StatusBadRequest, call{method: http.MethodGet, path: h5pPath(id, "results") + "?limit=101", token: c.teacher.token})
	export := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: h5pPath(id, "export"), token: c.teacher.token})
	content := string(export.body)
	for _, want := range []string{"\xef\xbb\xbfFull name,Email,Status", "\n'=cmd(),", c.student.Email + ",passed,true,true,8,0,10,0.8,65,1,completed,"} {
		if !strings.Contains(content, want) {
			t.Errorf("the CSV lacks %q:\n%s", want, content)
		}
	}
	if strings.Count(content, "\n") != 3 || export.header.Get("Cache-Control") != "private, no-store" ||
		!strings.Contains(export.header.Get("Content-Disposition"), ".csv") {
		t.Errorf("export = %v\n%s", export.header, content)
	}
	for _, rest := range []string{"results", "export"} {
		it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: h5pPath(id, rest), token: c.student.token})
	}

	// A new revision takes the place of the old files, and results stay.
	if denied := it.patchPackageAs(t, c.student.token, h5pPath(id), "baru.h5p", nil, h5pZip(t)); denied.status != http.StatusForbidden {
		t.Errorf("student update = %d %s", denied.status, denied.body)
	}
	replaced := it.patchPackageAs(t, c.teacher.token, h5pPath(id), "baru.h5p", nil, h5pZip(t, zipEntry{Name: "content/baru.png", Body: "png"}))
	if replaced.status != http.StatusOK {
		t.Fatalf("replace = %d %s", replaced.status, replaced.body)
	}
	second := decode[generated.H5pDetail](t, replaced)
	if second.Package.RevisionId == created.Package.RevisionId || second.Package.Filename != "baru.h5p" || second.Activity.Title != "=Kuis" ||
		second.ResultCount == nil || *second.ResultCount != 2 || it.storedFiles(t) != before+9 {
		t.Errorf("replaced = %+v, files %d, want %d", second, it.storedFiles(t), before+9)
	}
	if keys := it.packageKeys(t, id); len(keys) != 9 || !strings.Contains(keys[0], second.Package.RevisionId.String()) {
		t.Errorf("reported keys = %v, want the 9 of the new revision", keys)
	}
	for _, name := range []string{"index.html", "content/content.json"} {
		it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: launch.BasePath + name})
	}
	if own := it.getH5p(t, c.student.token, id).Result.MustGet(); own.Status != generated.H5pStatusPassed {
		t.Errorf("result after a new revision = %+v", own)
	}
	bad := it.patchPackageAs(t, c.teacher.token, h5pPath(id), "baru.h5p", map[string]string{"title": "Rusak"}, photosynthesis(t))
	if bad.status != http.StatusBadRequest || dbErrCode(t, bad) != pkgzip.CodeNotH5P || it.storedFiles(t) != before+9 {
		t.Errorf("bad replacement = %d %s", bad.status, bad.body)
	}
	if detail := it.getH5p(t, c.teacher.token, id); detail.Activity.Title != "=Kuis" || detail.Package.RevisionId != second.Package.RevisionId {
		t.Errorf("after a bad replacement = %+v", detail)
	}

	// A section with the activity stays; in the recycle bin nothing is served.
	launch = it.launchH5p(t, c.student.token, id)
	section := call{method: http.MethodDelete, path: coursePath(c.course.Id, "sections", c.week.Id.String()), token: c.teacher.token}
	wantCode(t, it.expect(t, http.StatusConflict, section), course.CodeSectionNotEmpty)
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: activityPath(id), token: c.teacher.token})
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: launch.BasePath + "index.html"})
	it.expect(t, http.StatusNotFound, statementsCall(c.student.token, id, launch.Nonce, h5pStatement(1, "attempted", true)))
	if keys := it.packageKeys(t, id); len(keys) != 9 {
		t.Errorf("reported keys in the recycle bin = %v, want 9", keys)
	}
	trashed := decode[generated.TrashList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: "/api/v1/admin/trash?type=activity&q=" + url.QueryEscape("=Kuis"), token: c.admin.token,
	}))
	index := slices.IndexFunc(trashed.Items, func(item generated.TrashItem) bool { return item.Id == id })
	if index < 0 || trashed.Items[index].EstimatedBytes != second.Package.TotalExtractedBytes {
		t.Errorf("recycle bin = %+v, want %d bytes", trashed.Items, second.Package.TotalExtractedBytes)
	}
	it.restore(t, http.StatusNoContent, c.admin.token, generated.TrashEntityActivity, id)
	it.expect(t, http.StatusOK, call{method: http.MethodGet, path: launch.BasePath + "index.html"})
	if own := it.getH5p(t, c.student.token, id).Result.MustGet(); !nullableIs(own.ScoreRaw, 8) {
		t.Errorf("result after a restore = %+v", own)
	}

	// Purging deletes the rows and the files.
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: activityPath(id), token: c.teacher.token})
	it.expect(t, http.StatusOK, call{method: http.MethodDelete, path: "/api/v1/admin/trash/activity/" + id.String(), token: c.admin.token})
	if after := it.storedFiles(t); after != before {
		t.Errorf("stored files after the purge = %d, want %d", after, before)
	}
	for _, table := range []string{"h5p_packages", "h5p_results"} {
		if rows := it.countRows(t, fmt.Sprintf("SELECT count(*) FROM %s WHERE activity_id = $1", table), id); rows != 0 {
			t.Errorf("%s after the purge = %d rows", table, rows)
		}
	}
	it.expect(t, http.StatusNoContent, section)
}

func TestIntegrationH5pStatementsRateLimit(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	id := it.newH5p(t, c, nil).Activity.Id
	statement := statementsCall(c.student.token, id, "NONCE123", h5pStatement(1, "attempted", true))
	for range it.limits.H5pStatements.Limit {
		it.expect(t, http.StatusOK, statement)
	}
	wantRateLimited(t, it.expect(t, http.StatusTooManyRequests, statement))
}
