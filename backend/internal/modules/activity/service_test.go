package activity

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

func ids(items []Item) []uuid.UUID {
	found := make([]uuid.UUID, len(items))
	for i, item := range items {
		found[i] = item.ID
	}
	return found
}

func TestReadAccess(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	hiddenSection := f.page(t, f.hidden, true)
	shown := f.page(t, f.visible, true)
	concealed := f.page(t, f.visible, false)

	system := rbac.ContextRef{Type: rbac.ContextSystem}
	category := rbac.ContextRef{Type: rbac.ContextCategory, ID: f.category}
	onShown := rbac.ContextRef{Type: rbac.ContextActivity, ID: shown}
	elsewhere := rbac.ContextRef{Type: rbac.ContextCourse, ID: uuid.New()}

	all := []uuid.UUID{shown, concealed, hiddenSection}
	open := []uuid.UUID{shown}
	tests := []struct {
		name string
		user uuid.UUID
		list []uuid.UUID // nil: listing is forbidden
		get  map[uuid.UUID]error
	}{
		{
			name: "course teacher", user: f.teacher, list: all,
			get: map[uuid.UUID]error{shown: nil, concealed: nil, hiddenSection: nil},
		},
		{
			name: "enrolled student", user: f.student, list: open,
			get: map[uuid.UUID]error{shown: nil, concealed: apperr.ErrNotFound, hiddenSection: apperr.ErrNotFound},
		},
		{
			name: "system administrator", user: f.grants.give(system, teacherCaps...), list: all,
			get: map[uuid.UUID]error{concealed: nil},
		},
		{
			name: "teacher of the category", user: f.grants.give(category, teacherCaps...), list: all,
			get: map[uuid.UUID]error{concealed: nil},
		},
		{
			name: "course creator without activity:manage",
			user: f.grants.give(category, CapActivityRead, CapCourseEdit), list: open,
			get: map[uuid.UUID]error{shown: nil, concealed: apperr.ErrNotFound},
		},
		{
			name: "student role assigned system wide", user: f.grants.give(system, studentCaps...),
			get: map[uuid.UUID]error{shown: apperr.ErrForbidden},
		},
		{
			name: "student of another course", user: f.grants.give(elsewhere, studentCaps...),
			get: map[uuid.UUID]error{shown: apperr.ErrForbidden},
		},
		{name: "stranger", user: uuid.New(), get: map[uuid.UUID]error{shown: apperr.ErrForbidden}},
		{
			name: "reader of one activity", user: f.grants.give(onShown, studentCaps...),
			get: map[uuid.UUID]error{shown: nil, concealed: apperr.ErrForbidden},
		},
		{
			name: "manager of one activity", user: f.grants.give(onShown, CapActivityManage),
			get: map[uuid.UUID]error{shown: nil, concealed: apperr.ErrForbidden},
		},
	}

	for _, tt := range tests {
		items, err := f.service.ListActivities(t.Context(), tt.user, f.course)
		switch {
		case tt.list == nil:
			if !errors.Is(err, apperr.ErrForbidden) {
				t.Errorf("%s: list = %v, %v, want ErrForbidden", tt.name, ids(items), err)
			}
		case err != nil || !slices.Equal(ids(items), tt.list):
			t.Errorf("%s: list = %v, %v, want %v", tt.name, ids(items), err, tt.list)
		}
		for activity, want := range tt.get {
			if _, err := f.service.GetActivity(t.Context(), tt.user, activity); !errors.Is(err, want) {
				t.Errorf("%s: get %v = %v, want %v", tt.name, activity, err, want)
			}
		}
	}

	delete(f.courses.sections, f.course) // the course was deleted
	if _, err := f.service.GetActivity(t.Context(), f.teacher, shown); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("activity of a deleted course = %v, want ErrNotFound", err)
	}
}

func TestCreateActivityValidation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	link, text, html, pdf := "https://example.com/a?b=1", "text", FormatHTML, "pdf"
	str := func(s string) *string { return &s }

	tests := map[string]struct {
		input NewActivity
		field string // empty: accepted
	}{
		"markdown page": {input: NewActivity{Kind: KindPage, Title: " Intro ", Body: &text}},
		"html page":     {input: NewActivity{Kind: KindPage, Title: "T", Format: &html}},
		"link":          {input: NewActivity{Kind: KindResource, Title: "T", ExternalURL: &link}},
		"no title":      {input: NewActivity{Kind: KindPage, Title: "  "}, field: "title"},
		"long title":    {input: NewActivity{Kind: KindPage, Title: strings.Repeat("a", maxTitleLen+1)}, field: "title"},
		"quiz":          {input: NewActivity{Kind: KindQuiz, Title: "T"}, field: "kind"},
		"assignment":    {input: NewActivity{Kind: KindAssignment, Title: "T"}, field: "kind"},
		"bad format":    {input: NewActivity{Kind: KindPage, Title: "T", Format: &pdf}, field: "content_format"},
		"null byte":     {input: NewActivity{Kind: KindPage, Title: "T", Body: str("a\x00")}, field: "body"},
		"long body":     {input: NewActivity{Kind: KindPage, Title: "T", Body: str(strings.Repeat("a", maxBodyLen+1))}, field: "body"},
		"page with url": {input: NewActivity{Kind: KindPage, Title: "T", ExternalURL: &link}, field: "external_url"},
		"link without url": {
			input: NewActivity{Kind: KindResource, Title: "T"}, field: "external_url",
		},
		"link with body": {
			input: NewActivity{Kind: KindResource, Title: "T", ExternalURL: &link, Body: &text}, field: "body",
		},
		"script url": {input: NewActivity{Kind: KindResource, Title: "T", ExternalURL: str("javascript:alert(1)")}, field: "external_url"},
		"data url":   {input: NewActivity{Kind: KindResource, Title: "T", ExternalURL: str("data:text/html,x")}, field: "external_url"},
		"relative":   {input: NewActivity{Kind: KindResource, Title: "T", ExternalURL: str("/path")}, field: "external_url"},
		"no host":    {input: NewActivity{Kind: KindResource, Title: "T", ExternalURL: str("https://:443/x")}, field: "external_url"},
		"user info":  {input: NewActivity{Kind: KindResource, Title: "T", ExternalURL: str("https://bank.com@evil.test/")}, field: "external_url"},
	}

	for name, tt := range tests {
		detail, err := f.service.CreateActivity(t.Context(), f.teacher, f.course, f.visible, tt.input)
		if tt.field == "" {
			if err != nil || detail.Title != strings.TrimSpace(tt.input.Title) {
				t.Errorf("%s: %+v, %v", name, detail, err)
			}
			continue
		}
		var invalid *apperr.ValidationError
		if !errors.As(err, &invalid) || invalid.Fields[tt.field] == "" {
			t.Errorf("%s: err = %v, want invalid %s", name, err, tt.field)
		}
	}
	if len(f.store.activities) != 3 || len(f.published.events) != 3 {
		t.Errorf("rows = %d, events = %v, want only the 3 valid ones", len(f.store.activities), f.published.events)
	}

	valid := NewActivity{Kind: KindPage, Title: "T"}
	for name, tt := range map[string]struct {
		user, course, section uuid.UUID
		want                  error
	}{
		"student":         {f.student, f.course, f.visible, apperr.ErrForbidden},
		"unknown course":  {f.teacher, uuid.New(), f.visible, apperr.ErrNotFound},
		"foreign section": {f.teacher, f.course, uuid.New(), apperr.ErrNotFound},
	} {
		if _, err := f.service.CreateActivity(t.Context(), tt.user, tt.course, tt.section, valid); !errors.Is(err, tt.want) {
			t.Errorf("%s = %v, want %v", name, err, tt.want)
		}
	}
}

func newFile(content string) NewFile {
	return NewFile{
		Title: "Handout", IsVisible: true, FileName: `C:\docs\Bab 1.pdf`, ContentType: "application/pdf",
		Size: int64(len(content)), Content: strings.NewReader(content),
	}
}

func TestCreateFileActivity(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	detail, err := f.service.CreateFileActivity(t.Context(), f.teacher, f.course, f.visible, newFile("content"))
	if err != nil {
		t.Fatalf("CreateFileActivity: %v", err)
	}
	resource := detail.Resource
	if resource == nil || resource.Type != ResourceFile || *resource.FileName != "Bab 1.pdf" ||
		*resource.MimeType != "application/pdf" || *resource.FileSize != 7 {
		t.Fatalf("resource = %+v", resource)
	}
	if string(f.files.objects[*resource.StorageKey]) != "content" || detail.DownloadURL == "" || detail.DownloadExpiresAt.IsZero() {
		t.Errorf("stored = %q, url = %q", f.files.objects[*resource.StorageKey], detail.DownloadURL)
	}
	if strings.Contains(*resource.StorageKey, "Bab") {
		t.Errorf("key %q contains the file name", *resource.StorageKey)
	}
	if !slices.Equal(f.published.events, []string{EventActivityCreated}) {
		t.Errorf("events = %v", f.published.events)
	}
}

// Nothing is stored for input that is refused.
func TestCreateFileActivityRefused(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tooLarge := newFile("x")
	tooLarge.Size = MaxFileSize + 1
	noName := newFile("x")
	noName.FileName = "dir/"

	for name, tt := range map[string]struct {
		user  uuid.UUID
		input NewFile
		want  error
	}{
		"student":   {f.student, newFile("x"), apperr.ErrForbidden},
		"empty":     {f.teacher, newFile(""), apperr.ErrValidation},
		"too large": {f.teacher, tooLarge, apperr.ErrValidation},
		"no name":   {f.teacher, noName, apperr.ErrValidation},
	} {
		if _, err := f.service.CreateFileActivity(t.Context(), tt.user, f.course, f.visible, tt.input); !errors.Is(err, tt.want) {
			t.Errorf("%s = %v, want %v", name, err, tt.want)
		}
	}
	if f.files.puts != 0 {
		t.Errorf("puts = %d, want 0", f.files.puts)
	}
}

// A section deleted after the service checked it, but before the insert, is
// found under lock: nothing is saved, announced or left in storage.
func TestCreateActivityInSectionDeletedMeanwhile(t *testing.T) {
	t.Parallel()
	gone := fmt.Errorf("course.LockLiveSection: %w", apperr.ErrNotFound)
	body := "text"

	for name, create := range map[string]func(f *fixture) error{
		"page": func(f *fixture) error {
			_, err := f.service.CreateActivity(t.Context(), f.teacher, f.course, f.visible,
				NewActivity{Kind: KindPage, Title: "Intro", Body: &body})
			return err
		},
		"file": func(f *fixture) error {
			_, err := f.service.CreateFileActivity(t.Context(), f.teacher, f.course, f.visible, newFile("content"))
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.store.liveSectionErr = gone

			if err := create(f); !errors.Is(err, apperr.ErrNotFound) {
				t.Fatalf("create = %v, want not found", err)
			}
			if len(f.store.activities) != 0 || len(f.published.events) != 0 || len(f.files.objects) != 0 {
				t.Errorf("activities = %d, events = %d, files = %d, want none",
					len(f.store.activities), len(f.published.events), len(f.files.objects))
			}
		})
	}
}

// A failed save must not leave a file behind, and must never remove the file of
// a row that may have been saved.
func TestCreateFileActivityCleanup(t *testing.T) {
	t.Parallel()
	failure := errors.New("database failure")
	tests := map[string]struct {
		arrange  func(f *fakeStore)
		keptFile bool
	}{
		"insert fails": {arrange: func(f *fakeStore) { f.createErr = failure }},
		"commit fails": {arrange: func(f *fakeStore) { f.commitErr = failure }},
		"commit applied but not acknowledged": {
			arrange:  func(f *fakeStore) { f.commitErr, f.commitApplies = failure, true },
			keptFile: true,
		},
		"commit and lookup fail": {
			arrange:  func(f *fakeStore) { f.commitErr, f.getErr = failure, failure },
			keptFile: true,
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			tt.arrange(f.store)

			_, err := f.service.CreateFileActivity(t.Context(), f.teacher, f.course, f.visible, newFile("content"))
			if !errors.Is(err, failure) {
				t.Fatalf("err = %v", err)
			}
			if kept := len(f.files.objects) == 1; f.files.puts != 1 || kept != tt.keptFile {
				t.Errorf("puts = %d, files = %d, want kept = %v", f.files.puts, len(f.files.objects), tt.keptFile)
			}
			if len(f.published.events) != 0 {
				t.Errorf("events = %v", f.published.events)
			}
		})
	}
}

func TestUpdateActivity(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	page := f.page(t, f.visible, true)
	link := "https://example.com"
	title, hidden, body := "New", false, "changed"

	if _, err := f.service.UpdateActivity(t.Context(), f.student, page, Changes{Title: &title}); !errors.Is(err, apperr.ErrForbidden) {
		t.Errorf("student = %v", err)
	}
	// A rejected field leaves the others unchanged.
	if _, err := f.service.UpdateActivity(t.Context(), f.teacher, page, Changes{Title: &title, ExternalURL: &link}); !errors.Is(err, apperr.ErrValidation) {
		t.Errorf("url on a page = %v", err)
	}
	if f.store.activities[page].Title != "Page" || len(f.published.events) != 0 {
		t.Errorf("activity = %+v, events = %v", f.store.activities[page], f.published.events)
	}

	detail, err := f.service.UpdateActivity(t.Context(), f.teacher, page, Changes{Title: &title, IsVisible: &hidden, Body: &body})
	if err != nil || detail.Title != title || detail.IsVisible || detail.Page.Body != body || detail.Page.Format != FormatMarkdown {
		t.Fatalf("detail = %+v, %v", detail, err)
	}

	file, err := f.service.CreateFileActivity(t.Context(), f.teacher, f.course, f.visible, newFile("x"))
	if err != nil {
		t.Fatal(err)
	}
	for name, changes := range map[string]Changes{"url": {ExternalURL: &link}, "body": {Body: &body}} {
		if _, err := f.service.UpdateActivity(t.Context(), f.teacher, file.ID, changes); !errors.Is(err, apperr.ErrValidation) {
			t.Errorf("%s on a file = %v, want ErrValidation", name, err)
		}
	}
}

func TestPageBodySanitizing(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	html, markdown := FormatHTML, FormatMarkdown
	dirty := `<p onclick="alert(1)">Hi <a href="javascript:alert(1)">x</a></p><script>alert(1)</script>`
	clean := `<p>Hi  x </p>`
	// Markdown may hold raw HTML; it is kept as written and sanitized when rendered.
	legacy := "# Bab 1\n\n<b>tebal</b> & 2 < 3 <script>alert(1)</script>"

	stored := func(id uuid.UUID) Page { return f.store.pages[id] }

	created, err := f.service.CreateActivity(t.Context(), f.teacher, f.course, f.visible,
		NewActivity{Kind: KindPage, Title: "Rich", Format: &html, Body: &dirty})
	if err != nil || created.Page.Body != clean || stored(created.ID).Body != clean {
		t.Fatalf("html page = %+v, stored %q, %v; want body %q", created.Page, stored(created.ID).Body, err, clean)
	}

	md, err := f.service.CreateActivity(t.Context(), f.teacher, f.course, f.visible,
		NewActivity{Kind: KindPage, Title: "Legacy", Format: &markdown, Body: &legacy})
	if err != nil || stored(md.ID).Body != legacy {
		t.Fatalf("markdown page stored %q, %v; want it unchanged", stored(md.ID).Body, err)
	}

	// Editing other fields leaves a markdown body alone.
	title := "Renamed"
	if _, err = f.service.UpdateActivity(t.Context(), f.teacher, md.ID, Changes{Title: &title}); err != nil || stored(md.ID).Body != legacy {
		t.Fatalf("title change stored %q, %v; want the markdown unchanged", stored(md.ID).Body, err)
	}

	// In order: each step starts from what the one before stored.
	steps := []struct {
		name    string
		page    uuid.UUID
		changes Changes
		want    string
	}{
		{"html body", created.ID, Changes{Body: &dirty}, clean},
		{"markdown body", md.ID, Changes{Body: &legacy}, legacy},
		{"markdown to html", md.ID, Changes{Format: &html}, "# Bab 1\n\n<b>tebal</b> &amp; 2 &lt; 3 "},
		{"html to markdown", md.ID, Changes{Format: &markdown, Body: &legacy}, legacy},
	}
	for _, step := range steps {
		detail, updateErr := f.service.UpdateActivity(t.Context(), f.teacher, step.page, step.changes)
		if updateErr != nil || detail.Page.Body != step.want || stored(step.page).Body != step.want {
			t.Errorf("%s: body %q, stored %q, %v; want %q", step.name, detail.Page.Body, stored(step.page).Body, updateErr, step.want)
		}
	}
}

func TestDeleteAndReorder(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a, b, c := f.page(t, f.visible, true), f.page(t, f.visible, true), f.page(t, f.visible, true)

	for name, order := range map[string][]uuid.UUID{
		"missing": {a, b}, "repeated": {a, b, b}, "foreign": {a, b, uuid.New()},
	} {
		if _, err := f.service.ReorderActivities(t.Context(), f.teacher, f.course, f.visible, order); !errors.Is(err, apperr.ErrValidation) {
			t.Errorf("%s = %v, want ErrValidation", name, err)
		}
	}
	items, err := f.service.ReorderActivities(t.Context(), f.teacher, f.course, f.visible, []uuid.UUID{c, b, a})
	if err != nil || !slices.Equal(ids(items), []uuid.UUID{c, b, a}) {
		t.Fatalf("reorder = %v, %v", ids(items), err)
	}
	// b did not move.
	if len(f.published.events) != 2 {
		t.Errorf("events = %v, want one per moved activity", f.published.events)
	}

	f.published.events = nil
	if err := f.service.DeleteActivity(t.Context(), f.student, b); !errors.Is(err, apperr.ErrForbidden) {
		t.Errorf("student delete = %v", err)
	}
	if err := f.service.DeleteActivity(t.Context(), f.teacher, b); err != nil {
		t.Fatal(err)
	}
	if f.store.activities[c].Position != 0 || f.store.activities[a].Position != 1 {
		t.Errorf("positions = %d, %d", f.store.activities[c].Position, f.store.activities[a].Position)
	}
	if !slices.Equal(f.published.events, []string{EventActivityDeleted}) {
		t.Errorf("events = %v", f.published.events)
	}
}

func TestContextResolver(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	activity := f.page(t, f.visible, true)
	category := rbac.ContextRef{Type: rbac.ContextCategory, ID: f.category}

	for name, tt := range map[string]struct {
		contextType rbac.ContextType
		id          uuid.UUID
		want        []rbac.ContextRef
	}{
		"activity": {rbac.ContextActivity, activity, []rbac.ContextRef{{Type: rbac.ContextCourse, ID: f.course}, category}},
		"unknown":  {rbac.ContextActivity, uuid.New(), nil},
		"course":   {rbac.ContextCourse, f.course, []rbac.ContextRef{category}},
	} {
		got, err := f.resolver.ResolveAncestors(t.Context(), tt.contextType, tt.id)
		if err != nil || !slices.Equal(got, tt.want) {
			t.Errorf("%s = %v, %v, want %v", name, got, err, tt.want)
		}
	}
}
