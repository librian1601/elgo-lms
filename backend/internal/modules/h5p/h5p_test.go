package h5p

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgserve"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip/pkgziptest"
)

type zipEntry = pkgziptest.Entry

func ptr[T any](v T) *T { return &v }

// library returns library.json of version 1.0.3, whose dependencies are given
// by name. It lists a stylesheet and a script.
func library(name string, dependencies ...string) string {
	needed := make([]string, len(dependencies))
	for i, dependency := range dependencies {
		needed[i] = fmt.Sprintf(`{"machineName":%q,"majorVersion":1,"minorVersion":0}`, dependency)
	}
	return fmt.Sprintf(`{"title":"x","machineName":%q,"majorVersion":1,"minorVersion":"0","patchVersion":3,"runnable":1,
		"preloadedCss":[{"path":"css/a.css"}],"preloadedJs":[{"path":"a.js"}],"preloadedDependencies":[%s],
		"editorDependencies":[{"machineName":"H5PEditor.Absent","majorVersion":1,"minorVersion":0}]}`, name, strings.Join(needed, ","))
}

func folder(name string, dependencies ...string) []zipEntry {
	return []zipEntry{
		{Name: name + "-1.0/library.json", Body: library(name, dependencies...)},
		{Name: name + "-1.0/css/a.css", Body: "p{}"}, {Name: name + "-1.0/a.js", Body: "run()"},
	}
}

const quizManifest = `{"title":"Kuis &amp; Latihan","language":"id","mainLibrary":"H5P.Quiz","embedTypes":["div"],"license":"U",
	"preloadedDependencies":[{"machineName":"H5P.Quiz","majorVersion":"1","minorVersion":"0"},{"machineName":"H5P.Button","majorVersion":1,"minorVersion":0}]}`

// quiz is a package with the given h5p.json, content.json and libraries.
func quiz(manifest, content string, libraries ...[]zipEntry) []zipEntry {
	return slices.Concat([]zipEntry{{Name: "h5p.json", Body: manifest}, {Name: "content/content.json", Body: content}}, slices.Concat(libraries...))
}

func open(t *testing.T, entries []zipEntry) *pkgzip.Archive {
	t.Helper()
	raw := pkgziptest.Zip(t, entries...)
	archive, err := pkgzip.Open(bytes.NewReader(raw), int64(len(raw)), limits(MaxPackageBytes))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	return archive
}

func TestReadManifest(t *testing.T) {
	t.Parallel()
	entries := quiz("\xef\xbb\xbf"+quizManifest, "\xef\xbb\xbf {\"soal\":1}\n",
		folder("H5P.Quiz", "H5P.Question", "H5P.Button"), folder("H5P.Question", "H5P.Button", "FontAwesome"),
		folder("H5P.Button", "FontAwesome"), folder("FontAwesome"), folder("H5PEditor.Quiz"),
		[]zipEntry{
			{Name: "H5P.Quiz-1.0/language/id.json", Body: "{}"}, {Name: "H5P.Quiz-1.0/semantics.json", Body: "[]"},
			{Name: "H5P.Quiz-1.0/upgrades.js", Body: "x"}, {Name: "H5P.Quiz-1.0/presave.js", Body: "x"},
			{Name: "H5P.Quiz-1.0/demo.html", Body: "x"}, {Name: "H5P.Quiz-1.0/images/language.svg", Body: "<svg/>"},
			{Name: "content/images/foto 1.png", Body: "png"}, {Name: "content/page.html", Body: "x"}, {Name: "index.html", Body: "x"},
		})
	archive := open(t, entries)
	m, err := readManifest(archive)
	if err != nil {
		t.Fatalf("readManifest: %v", err)
	}
	if m.title != "Kuis & Latihan" || m.mainLibrary != "H5P.Quiz" || m.mainVersion != "1.0.3" || !json.Valid(m.meta) {
		t.Errorf("manifest = %+v", m)
	}
	var order []string
	for _, l := range m.libraries {
		order = append(order, l.MachineName)
	}
	// Dependencies first, each library once, editing tools not at all.
	if want := []string{"FontAwesome", "H5P.Button", "H5P.Question", "H5P.Quiz"}; !slices.Equal(order, want) {
		t.Errorf("load order = %v, want %v", order, want)
	}
	if last := m.libraries[3]; !slices.Equal(last.CSS, []string{"H5P.Quiz-1.0/css/a.css"}) || !slices.Equal(last.JS, []string{"H5P.Quiz-1.0/a.js"}) ||
		last.Folder != "H5P.Quiz-1.0" || last.Patch != 3 {
		t.Errorf("main library = %+v", last)
	}

	kept, err := m.playerFiles(archive)
	if err != nil {
		t.Fatalf("playerFiles: %v", err)
	}
	var names []string
	for _, file := range kept.Files() {
		names = append(names, file.Path)
	}
	slices.Sort(names)
	want := []string{"H5P.Quiz-1.0/images/language.svg", "content/content.json", "content/images/foto 1.png"}
	for _, name := range order {
		want = append(want, name+"-1.0/library.json", name+"-1.0/css/a.css", name+"-1.0/a.js")
	}
	slices.Sort(want)
	if !slices.Equal(names, want) {
		t.Errorf("kept files = %v\nwant %v", names, want)
	}
}

func TestReadManifestGoesByTheContentOfFolders(t *testing.T) {
	t.Parallel()
	named := []zipEntry{
		{Name: "quiz library/library.json", Body: library("H5P.Quiz")},
		{Name: "quiz library/css/a.css", Body: "p{}"}, {Name: "quiz library/a.js", Body: "run()"},
	}
	manifest := `{"title":"x","mainLibrary":"H5P.Quiz","preloadedDependencies":[{"machineName":"H5P.Quiz","majorVersion":1,"minorVersion":0}],
		"dynamicDependencies":[{"machineName":"H5P.Button","majorVersion":1,"minorVersion":0}]}`
	m, err := readManifest(open(t, quiz(manifest, "{}", named, folder("H5P.Button"))))
	if err != nil || len(m.libraries) != 2 || m.libraries[0].Folder != "quiz library" || m.libraries[1].MachineName != "H5P.Button" {
		t.Errorf("readManifest = %+v, %v", m, err)
	}
}

func TestRejectedPackages(t *testing.T) {
	t.Parallel()
	with := func(from, to string) string { return strings.Replace(quizManifest, from, to, 1) }
	good := slices.Concat(folder("H5P.Quiz"), folder("H5P.Button"))
	for name, tt := range map[string]struct {
		entries []zipEntry
		code    string
		names   string
	}{
		"no h5p.json":        {slices.Concat([]zipEntry{{Name: "content/content.json", Body: "{}"}}, good), pkgzip.CodeNotH5P, "h5p.json"},
		"no content.json":    {slices.Concat([]zipEntry{{Name: "h5p.json", Body: quizManifest}}, good), pkgzip.CodeNotH5P, "content/content.json"},
		"broken h5p.json":    {quiz(`{"title":`, "{}", good), pkgzip.CodeH5PInvalid, "h5p.json"},
		"h5p.json is a list": {quiz(`[]`, "{}", good), pkgzip.CodeH5PInvalid, "h5p.json"},
		"empty h5p.json":     {quiz(``, "{}", good), pkgzip.CodeH5PInvalid, "h5p.json"},
		"broken content":     {quiz(quizManifest, `{"a":}`, good), pkgzip.CodeH5PInvalid, "content.json"},
		"empty content":      {quiz(quizManifest, " ", good), pkgzip.CodeH5PInvalid, "content.json"},
		"no title":           {quiz(with("Kuis &amp; Latihan", " "), "{}", good), pkgzip.CodeH5PInvalid, "title"},
		"NUL in the title":   {quiz(with("Kuis", `\u0000`), "{}", good), pkgzip.CodeH5PInvalid, "title"},
		"NUL elsewhere":      {quiz(with(`"U"`, `"\u0000"`), "{}", good), pkgzip.CodeH5PInvalid, "null"},
		"no main library":    {quiz(with(`"mainLibrary"`, `"x"`), "{}", good), pkgzip.CodeH5PInvalid, "mainLibrary"},
		"odd main library":   {quiz(with(`"mainLibrary":"H5P.Quiz"`, `"mainLibrary":"../x"`), "{}", good), pkgzip.CodeH5PInvalid, "mainLibrary"},
		"no dependencies":    {quiz(with(`"preloadedDependencies"`, `"x"`), "{}", good), pkgzip.CodeH5PInvalid, "preloadedDependencies"},
		"unlisted main":      {quiz(with(`"mainLibrary":"H5P.Quiz"`, `"mainLibrary":"H5P.Else"`), "{}", good), pkgzip.CodeH5PInvalid, "H5P.Else"},
		"odd version":        {quiz(with(`"majorVersion":"1"`, `"majorVersion":"one"`), "{}", good), pkgzip.CodeH5PInvalid, "h5p.json"},
		"missing library":    {quiz(quizManifest, "{}", folder("H5P.Quiz")), pkgzip.CodeLibraryMissing, "H5P.Button 1.0"},
		"missing further on": {quiz(quizManifest, "{}", folder("H5P.Quiz", "H5P.Deep"), folder("H5P.Button")), pkgzip.CodeLibraryMissing, "H5P.Deep 1.0"},
		"other version":      {quiz(with(`"minorVersion":"0"`, `"minorVersion":"7"`), "{}", good), pkgzip.CodeLibraryMissing, "H5P.Quiz 1.7"},
		"circle":             {quiz(quizManifest, "{}", folder("H5P.Quiz", "H5P.A"), folder("H5P.A", "H5P.B"), folder("H5P.B", "H5P.A"), folder("H5P.Button")), pkgzip.CodeLibraryCycle, "H5P.A 1.0 → H5P.B 1.0 → H5P.A 1.0"},
		"needs itself":       {quiz(quizManifest, "{}", folder("H5P.Quiz", "H5P.Quiz"), folder("H5P.Button")), pkgzip.CodeLibraryCycle, "H5P.Quiz 1.0 → H5P.Quiz 1.0"},
		"broken library":     {quiz(quizManifest, "{}", good, []zipEntry{{Name: "H5P.C-1.0/library.json", Body: "{"}}), pkgzip.CodeH5PInvalid, "H5P.C-1.0/library.json"},
		"nameless library":   {quiz(quizManifest, "{}", good, []zipEntry{{Name: "H5P.C-1.0/library.json", Body: "{}"}}), pkgzip.CodeH5PInvalid, "H5P.C-1.0/library.json"},
		"same library twice": {quiz(quizManifest, "{}", good, []zipEntry{{Name: "copy/library.json", Body: library("H5P.Quiz")}}), pkgzip.CodeH5PInvalid, "copy"},
		"missing script":     {quiz(quizManifest, "{}", folder("H5P.Quiz")[:2], folder("H5P.Button")), pkgzip.CodeBrokenReference, "H5P.Quiz-1.0/a.js"},
		"script outside": {quiz(quizManifest, "{}", folder("H5P.Button"), []zipEntry{
			{Name: "H5P.Quiz-1.0/library.json", Body: strings.Replace(library("H5P.Quiz"), `"a.js"`, `"../../a.js"`, 1)},
			{Name: "H5P.Quiz-1.0/css/a.css", Body: "p{}"},
		}), pkgzip.CodeUnsafePath, ""},
		"script is an image": {quiz(quizManifest, "{}", folder("H5P.Button"), []zipEntry{
			{Name: "H5P.Quiz-1.0/library.json", Body: strings.Replace(library("H5P.Quiz"), `"a.js"`, `"a.png"`, 1)},
			{Name: "H5P.Quiz-1.0/css/a.css", Body: "p{}"}, {Name: "H5P.Quiz-1.0/a.png", Body: "x"},
		}), pkgzip.CodeH5PInvalid, "a.png"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			archive := open(t, tt.entries)
			m, err := readManifest(archive)
			if err == nil {
				_, err = m.playerFiles(archive)
			}
			var invalid *apperr.ValidationError
			if !errors.As(err, &invalid) || invalid.Code != tt.code || !strings.Contains(invalid.Fields[pkgzip.Field], tt.names) {
				t.Errorf("err = %v %+v, want %s naming %q", err, invalid, tt.code, tt.names)
			}
		})
	}
}

// ---- page ----

func TestRenderPage(t *testing.T) {
	t.Parallel()
	hostile := "</script><script>alert(1)</script><!--\u2028"
	content, err := json.Marshal(map[string]string{"text": hostile})
	if err != nil {
		t.Fatal(err)
	}
	// Written as it can be in a package, without any escapes.
	content = []byte(strings.NewReplacer(`\u003c`, "<", `\u003e`, ">").Replace(string(content)))
	meta, err := json.Marshal(map[string]any{"title": hostile, "language": "id", "license": "U", "authors": []any{map[string]string{"name": "Ani"}}})
	if err != nil {
		t.Fatal(err)
	}
	activityID := uuid.New()
	const base = "/pkg/TOKEN/"
	page, err := renderPage(Package{
		ActivityID: activityID, Title: hostile, MainLibrary: "H5P.Quiz", MainLibraryVersion: "1.0.3", Meta: meta,
		Libraries: []Library{
			{MachineName: "H5P.Button", Major: 1, Folder: "tombol \"1\"", CSS: []string{}, JS: []string{"tombol \"1\"/a b.js"}},
			{MachineName: "H5P.Quiz", Major: 1, Patch: 3, Folder: "H5P.Quiz-1.0", CSS: []string{"H5P.Quiz-1.0/css/a.css"}, JS: []string{"H5P.Quiz-1.0/a.js"}},
		},
	}, content, "NONCE", base, 70)
	if err != nil {
		t.Fatalf("renderPage: %v", err)
	}
	text := string(page)
	if strings.Contains(text, "alert(1)</script>") || strings.Contains(text, "<script>") {
		t.Errorf("the content breaks out of its element:\n%s", text)
	}
	found := regexp.MustCompile(`(?s)<script type="application/json" id="__elgo_h5p_init">(.*?)</script>`).FindStringSubmatch(text)
	if found == nil {
		t.Fatalf("no state in the page:\n%s", text)
	}
	var state struct {
		Nonce       string
		Sequence    int
		Integration struct {
			URLLibraries       string
			LibraryDirectories map[string]string
			SaveFreq           any
			User               any
			Contents           map[string]struct {
				Library, JSONContent, ContentURL, URL string
				Styles, Scripts                       []string
				Metadata                              map[string]any
			}
			L10n map[string]map[string]string
		}
	}
	if err = json.Unmarshal([]byte(found[1]), &state); err != nil {
		t.Fatalf("state: %v", err)
	}
	shown := state.Integration.Contents["cid-1"]
	if state.Nonce != "NONCE" || state.Sequence != 70 || shown.JSONContent != string(content) || shown.Library != "H5P.Quiz 1.0" || shown.ContentURL != "/pkg/TOKEN/content" ||
		shown.URL != "urn:uuid:"+activityID.String() || shown.Metadata["license"] != "U" {
		t.Errorf("content = %+v", shown)
	}
	if state.Integration.URLLibraries != "/pkg/TOKEN" || state.Integration.SaveFreq != false || state.Integration.User != nil ||
		state.Integration.LibraryDirectories["H5P.Button-1.0"] != "tombol%20%221%22" || state.Integration.L10n["H5P"]["close"] != "Tutup" {
		t.Errorf("integration = %+v", state.Integration)
	}

	var sources []string
	for _, match := range regexp.MustCompile(`(?:src|href)="([^"]*)"`).FindAllStringSubmatch(text, -1) {
		if !strings.HasPrefix(match[1], base) {
			t.Errorf("the page loads %q from elsewhere", match[1])
		}
		sources = append(sources, strings.TrimPrefix(match[1], base))
	}
	want := []string{"__elgo_h5p_bridge.js"}
	for _, name := range coreStyles {
		want = append(want, "__elgo_h5p/"+name)
	}
	want = append(want, "H5P.Quiz-1.0/css/a.css")
	for _, name := range coreScripts {
		want = append(want, "__elgo_h5p/"+name)
	}
	want = append(want, "tombol%20%221%22/a%20b.js", "H5P.Quiz-1.0/a.js")
	if !slices.Equal(sources, want) {
		t.Errorf("loaded files = %v\nwant %v", sources, want)
	}
}

func TestCoreIsComplete(t *testing.T) {
	t.Parallel()
	for _, name := range slices.Concat(coreScripts, coreStyles) {
		if file, found, err := coreFile(name); err != nil || !found || len(file.Content) == 0 {
			t.Errorf("coreFile(%s) = %t, %v", name, found, err)
		}
	}
	for _, name := range []string{"", ".", "js", "../bridge.js", "js/../../bridge.js", "js/none.js", "LICENSE", "/js/h5p.js"} {
		if _, found, err := coreFile(name); err != nil || found {
			t.Errorf("coreFile(%q) = %t, %v, want nothing", name, found, err)
		}
	}

	var texts map[string]map[string]string
	if err := json.Unmarshal(textsJSON, &texts); err != nil {
		t.Fatal(err)
	}
	if len(texts["id"]) != len(texts["en"]) {
		t.Errorf("%d Indonesian texts for %d English ones", len(texts["id"]), len(texts["en"]))
	}
	usedText := regexp.MustCompile(`H5P\.t\(['"](\w+)['"]\)`)
	stylesheetURL := regexp.MustCompile(`url\(["']?([^"')?#]+)`)
	err := fs.WalkDir(coreFiles, "player/core", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		raw, err := coreFiles.ReadFile(name)
		if err != nil {
			return err
		}
		if strings.HasSuffix(name, ".js") && !strings.HasSuffix(name, "jquery.js") {
			for _, match := range usedText.FindAllSubmatch(raw, -1) {
				for _, language := range []string{"id", "en"} {
					if texts[language][string(match[1])] == "" {
						t.Errorf("%s uses the text %s, which has no %s translation", name, match[1], language)
					}
				}
			}
		}
		if strings.HasSuffix(name, ".css") {
			for _, match := range stylesheetURL.FindAllSubmatch(raw, -1) {
				address := string(match[1])
				if strings.HasPrefix(address, "data:") {
					continue
				}
				if _, found, fileErr := coreFile(strings.TrimPrefix(address, "../")); fileErr != nil || !found {
					t.Errorf("%s refers to %s, which is not here", name, address)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestGeneratedFiles(t *testing.T) {
	t.Parallel()
	service := &Service{}
	for name, want := range map[string]string{
		"__elgo_h5p_bridge.js":                "text/javascript; charset=utf-8",
		"__elgo_h5p/js/h5p.js":                "text/javascript; charset=utf-8",
		"__elgo_h5p/fonts/h5p-core-30.woff2":  "font/woff2",
		"__elgo_h5p/styles/none.css":          "",
		"H5P.Quiz-1.0/a.js":                   "",
		"content/content.json":                "",
		"__elgo_h5p/../__elgo_h5p_bridge.js":  "",
		"__elgo_h5p/js/__elgo_h5p_bridge.jsx": "",
	} {
		file, found, err := service.GeneratedFile(t.Context(), pkgserve.Claims{}, "/pkg/T/", name)
		if err != nil || found != (want != "") || file.ContentType != want || file.Launched || file.LoadsPackage {
			t.Errorf("GeneratedFile(%s) = %s, %t, %v", name, file.ContentType, found, err)
		}
	}
	for _, forbidden := range []string{"allow-same-origin", "http://", "eval("} {
		code := regexp.MustCompile(`(?s)/\*.*?\*/|//[^\n]*`).ReplaceAllString(string(bridgeScript), "")
		if strings.Contains(code, forbidden) {
			t.Errorf("the bridge contains %s", forbidden)
		}
	}
}

func TestFirstSequenceRisesWithEveryLoad(t *testing.T) {
	t.Parallel()
	launched := time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)
	claims := pkgserve.Claims{ExpiresAt: launched.Add(pkgserve.TokenTTL)}
	for after, want := range map[time.Duration]int{
		-time.Second: 0, 0: 0, 250 * time.Millisecond: 2, time.Minute: 600, pkgserve.TokenTTL: 72000,
	} {
		service := &Service{now: func() time.Time { return launched.Add(after) }}
		if got := service.firstSequence(claims); got != want {
			t.Errorf("%s after the launch = %d, want %d", after, got, want)
		}
	}
}

// ---- rules ----

func TestReportValidate(t *testing.T) {
	t.Parallel()
	many := make([]Statement, maxStatements+1)
	for i := range many {
		many[i] = Statement{Sequence: int32(i + 1), Verb: VerbAnswered}
	}
	one := func(change func(*Statement)) Report {
		s := Statement{Sequence: 1, Verb: VerbAnswered, Root: true}
		change(&s)
		return Report{Session: "NONCE123", Statements: []Statement{s}}
	}
	score := func(raw, lowest, highest, scaled *float64) Report {
		return one(func(s *Statement) { s.Score = Score{Raw: raw, Min: lowest, Max: highest, Scaled: scaled} })
	}
	nan := func() *float64 { v := 0.0; v /= v; return &v }()
	for name, tt := range map[string]struct {
		report Report
		field  string
	}{
		"plain":             {one(func(*Statement) {}), ""},
		"identifier":        {one(func(s *Statement) { s.Verb = "http://adlnet.gov/expapi/verbs/completed" }), ""},
		"secure identifier": {one(func(s *Statement) { s.Verb = "https://adlnet.gov/expapi/verbs/passed" }), ""},
		"score":             {score(ptr(7.0), ptr(0.0), ptr(10.0), ptr(0.7)), ""},
		"no points at all":  {score(ptr(0.0), ptr(0.0), ptr(0.0), nil), ""},
		"negative scale":    {score(nil, nil, nil, ptr(-1.0)), ""},
		"full":              {Report{Session: "NONCE123", Statements: many[:maxStatements]}, ""},
		"no session":        {Report{Statements: many[:1]}, "session"},
		"odd session":       {Report{Session: "a b c d e f", Statements: many[:1]}, "session"},
		"nothing":           {Report{Session: "NONCE123"}, "statements"},
		"too many":          {Report{Session: "NONCE123", Statements: many}, "statements"},
		"no sequence":       {one(func(s *Statement) { s.Sequence = 0 }), "statements[0].sequence"},
		"repeated sequence": {Report{Session: "NONCE123", Statements: []Statement{many[0], many[0]}}, "statements[1].sequence"},
		"other verb":        {one(func(s *Statement) { s.Verb = "http://adlnet.gov/expapi/verbs/voided" }), "statements[0].verb"},
		"other namespace":   {one(func(s *Statement) { s.Verb = "http://evil.example/expapi/verbs/completed" }), "statements[0].verb"},
		"scale above one":   {score(nil, nil, nil, ptr(1.01)), "statements[0].result.score"},
		"scale is NaN":      {score(nil, nil, nil, nan), "statements[0].result.score"},
		"raw is NaN":        {score(nan, nil, nil, nil), "statements[0].result.score"},
		"huge":              {score(ptr(1e9), nil, nil, nil), "statements[0].result.score"},
		"above the highest": {score(ptr(11.0), ptr(0.0), ptr(10.0), nil), "statements[0].result.score"},
		"below the lowest":  {score(ptr(-1.0), ptr(0.0), ptr(10.0), nil), "statements[0].result.score"},
		"upside down":       {score(nil, ptr(5.0), ptr(1.0), nil), "statements[0].result.score"},
		"clock":             {one(func(s *Statement) { s.Duration = "00:01:00" }), "statements[0].result.duration"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := tt.report.validate()
			if tt.field == "" {
				if err != nil {
					t.Errorf("validate = %v", err)
				}
				return
			}
			var invalid *apperr.ValidationError
			if !errors.As(err, &invalid) || invalid.Fields[tt.field] == "" {
				t.Errorf("validate = %v %+v, want a problem of %s", err, invalid, tt.field)
			}
		})
	}
}

func TestParseDuration(t *testing.T) {
	t.Parallel()
	for raw, want := range map[string]int32{
		"PT0S": 0, "PT12.5S": 13, "PT0.68S": 1, "PT1M": 60, "PT2H3M4S": 7384, "PT90M": 5400, "PT999H": maxSessionSeconds,
		"PT": -1, "": -1, "P1D": -1, "PT5": -1, "PT-5S": -1, "PTNaNS": -1, "PT1S2M": -1, "12": -1, "PT1.5M": -1,
	} {
		got, valid := parseDuration(raw)
		if valid != (want >= 0) || (valid && got != want) {
			t.Errorf("parseDuration(%q) = %d, %t, want %d", raw, got, valid, want)
		}
	}
}

func TestRecord(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 12, 27, 8, 0, 0, 0, time.UTC)
	root := func(sequence int32, verb string) Statement {
		return Statement{Sequence: sequence, Verb: verb, Root: true}
	}
	scored := func(s Statement, raw, highest float64, success bool, duration string) Statement {
		s.Score = Score{Raw: &raw, Min: ptr(0.0), Max: &highest, Scaled: ptr(raw / highest)}
		s.Success, s.Completion, s.Duration = &success, ptr(true), duration
		return s
	}
	result := Result{Status: StatusInProgress, FirstInteractedAt: start}
	step := 0
	record := func(session string, statements ...Statement) (int, bool) {
		step++
		return result.record(Report{Session: session, Statements: statements}, start.Add(time.Duration(step)*time.Minute))
	}
	check := func(when, status string, completed bool, raw float64, seconds, count int32) {
		t.Helper()
		if result.Status != status || result.Completed != completed || (result.CompletedAt != nil) != completed ||
			valueOr(result.Score.Raw, -1) != raw || result.DurationSeconds != seconds || result.StatementCount != count {
			t.Errorf("%s: %+v (raw %v)", when, result, valueOr(result.Score.Raw, -1))
		}
	}

	record("first", root(1, VerbAttempted))
	check("opened", StatusInProgress, false, -1, 0, 1)

	// A question of a set is right, which says nothing of the set.
	question := scored(Statement{Sequence: 2, Verb: VerbAnswered}, 1, 1, true, "PT5S")
	if added, achieved := record("first", question, root(3, VerbProgressed)); added != 2 || achieved {
		t.Errorf("answer to a question = %d, %t", added, achieved)
	}
	check("a question answered", StatusInProgress, false, -1, 0, 3)

	if _, achieved := record("first", scored(root(4, VerbCompleted), 4, 10, false, "PT60S")); !achieved {
		t.Error("completing the set does not count")
	}
	check("completed badly", StatusFailed, true, 4, 60, 4)
	completedAt := *result.CompletedAt

	// The same request again, as after a lost response.
	before := result.UpdatedAt
	if added, achieved := record("first", scored(root(4, VerbCompleted), 4, 10, false, "PT60S")); added != 0 || achieved || result.UpdatedAt != before {
		t.Errorf("repeated statement = %d, %t", added, achieved)
	}
	check("sent again", StatusFailed, true, 4, 60, 4)

	// Within a session the time goes on; it is not added up.
	record("first", scored(root(5, VerbCompleted), 9, 10, true, "PT90S"))
	check("better", StatusPassed, true, 9, 90, 5)

	// A later and worse session adds time, and takes nothing away.
	record("second", scored(root(1, VerbCompleted), 2, 10, false, "PT30S"), root(2, VerbFailed), root(3, VerbAttempted))
	check("worse later", StatusPassed, true, 9, 120, 8)
	if *result.CompletedAt != completedAt || *result.LastVerb != VerbAttempted {
		t.Errorf("completed at %v, last verb %s", result.CompletedAt, *result.LastVerb)
	}

	// The first session is still known when it comes back.
	if added, _ := record("first", root(5, VerbCompleted)); added != 0 {
		t.Error("a statement of an earlier session was counted twice")
	}
	for i := range maxSessions + 2 {
		record(fmt.Sprintf("later-%d", i), root(1, VerbAttempted))
	}
	if len(result.Sessions) != maxSessions || result.Sessions[maxSessions-1].ID != fmt.Sprintf("later-%d", maxSessions+1) {
		t.Errorf("sessions = %+v", result.Sessions)
	}
}

func TestStatusFollowsVerbs(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		statement Statement
		status    string
		completed bool
	}{
		"attempted":              {Statement{Verb: VerbAttempted, Root: true}, StatusInProgress, false},
		"progressed":             {Statement{Verb: VerbProgressed, Root: true}, StatusInProgress, false},
		"answered":               {Statement{Verb: VerbAnswered, Root: true}, StatusInProgress, false},
		"completed":              {Statement{Verb: VerbCompleted, Root: true}, StatusCompleted, true},
		"passed":                 {Statement{Verb: VerbPassed, Root: true}, StatusPassed, true},
		"failed":                 {Statement{Verb: VerbFailed, Root: true}, StatusFailed, false},
		"answer with completion": {Statement{Verb: VerbAnswered, Root: true, Completion: ptr(true)}, StatusCompleted, true},
		"not complete":           {Statement{Verb: VerbAnswered, Root: true, Completion: ptr(false), Success: ptr(false)}, StatusFailed, false},
		"part completed":         {Statement{Verb: VerbCompleted, Completion: ptr(true), Success: ptr(true)}, StatusInProgress, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tt.statement.Sequence = 1
			result := Result{Status: StatusInProgress}
			_, achieved := result.record(Report{Session: "s", Statements: []Statement{tt.statement}}, time.Now())
			if result.Status != tt.status || result.Completed != tt.completed || achieved != tt.completed {
				t.Errorf("status = %s, completed = %t, achieved = %t", result.Status, result.Completed, achieved)
			}
		})
	}
}

func TestBetterThan(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		next, current Score
		want          bool
	}{
		"first":              {Score{Raw: ptr(0.0)}, Score{}, true},
		"nothing":            {Score{Max: ptr(5.0)}, Score{}, false},
		"higher":             {Score{Scaled: ptr(0.8)}, Score{Scaled: ptr(0.7)}, true},
		"equal":              {Score{Scaled: ptr(0.7)}, Score{Scaled: ptr(0.7)}, false},
		"other scale":        {Score{Raw: ptr(3.0), Max: ptr(4.0)}, Score{Raw: ptr(5.0), Max: ptr(10.0)}, true},
		"scaled against raw": {Score{Scaled: ptr(0.4)}, Score{Raw: ptr(5.0), Max: ptr(10.0)}, false},
		"a scale says more":  {Score{Raw: ptr(1.0), Max: ptr(2.0)}, Score{Raw: ptr(9.0)}, true},
		"without a scale":    {Score{Raw: ptr(9.0)}, Score{Scaled: ptr(0.1)}, false},
		"points only":        {Score{Raw: ptr(9.0)}, Score{Raw: ptr(3.0)}, true},
		"no points to get":   {Score{Raw: ptr(0.0), Max: ptr(0.0)}, Score{Scaled: ptr(0.0)}, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := tt.next.betterThan(tt.current); got != tt.want {
				t.Errorf("betterThan = %t, want %t", got, tt.want)
			}
		})
	}
}

func TestWindow(t *testing.T) {
	t.Parallel()
	opens := time.Date(2026, 12, 27, 8, 0, 0, 0, time.UTC)
	closes := opens.Add(time.Hour)
	w := Window{OpenAt: &opens, CloseAt: &closes}
	for name, tt := range map[string]struct {
		now   time.Time
		grace time.Duration
		code  string
	}{
		"before":       {opens.Add(-time.Second), trackingGrace, CodeNotOpen},
		"at opening":   {opens, 0, ""},
		"at closing":   {closes, 0, CodeClosed},
		"in grace":     {closes.Add(59 * time.Second), trackingGrace, ""},
		"beyond grace": {closes.Add(time.Minute), trackingGrace, CodeClosed},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			err := w.checkOpen(tt.now, tt.grace)
			var conflict *apperr.ConflictError
			if (tt.code == "") != (err == nil) || (err != nil && (!errors.As(err, &conflict) || conflict.Code != tt.code)) {
				t.Errorf("checkOpen = %v, want %q", err, tt.code)
			}
		})
	}
	if _, err := w.apply(Changes{CloseAt: Optional[time.Time]{Set: true, Value: &opens}}); !errors.Is(err, apperr.ErrValidation) {
		t.Errorf("closing at the opening time = %v", err)
	}
	if cleared, err := w.apply(Changes{OpenAt: Optional[time.Time]{Set: true}}); err != nil || cleared.OpenAt != nil || cleared.CloseAt == nil {
		t.Errorf("clearing the opening time = %+v, %v", cleared, err)
	}
}

func TestRenderCSV(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 27, 8, 0, 0, 0, time.UTC)
	raw, err := renderCSV([]ResultRow{
		{Participant: Person{FullName: "=HYPERLINK(\"x\")", Email: "@ani"}, Result: Result{
			Status: StatusPassed, Completed: true, Success: ptr(true), Score: Score{Raw: ptr(-2.0), Scaled: ptr(-0.5)},
			DurationSeconds: 75, StatementCount: 4, LastVerb: ptr(VerbPassed), FirstInteractedAt: at, CompletedAt: &at, UpdatedAt: at,
		}},
		{Participant: Person{FullName: "\tBudi"}, Result: Result{Status: StatusInProgress, FirstInteractedAt: at, UpdatedAt: at}},
	})
	if err != nil {
		t.Fatalf("renderCSV: %v", err)
	}
	lines := strings.Split(string(raw), "\n")
	if !strings.HasPrefix(lines[0], "\ufeffFull name,") ||
		lines[1] != `"'=HYPERLINK(""x"")",'@ani,passed,true,true,'-2,,,'-0.5,75,4,passed,2026-12-27T08:00:00Z,2026-12-27T08:00:00Z,2026-12-27T08:00:00Z` ||
		lines[2] != `'`+"\tBudi"+`,,in_progress,false,,,,,,0,0,,2026-12-27T08:00:00Z,,2026-12-27T08:00:00Z` {
		t.Errorf("csv =\n%s", raw)
	}
	for _, cell := range []string{"=1", "+1", "-1", "@x", "\tx", "\rx"} {
		if SafeCell(cell) != "'"+cell {
			t.Errorf("SafeCell(%q) = %q", cell, SafeCell(cell))
		}
	}
	if SafeCell("a=1") != "a=1" || SafeCell("") != "" {
		t.Error("SafeCell changes harmless cells")
	}
}
