package forum

import (
	"errors"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

func TestGroupRules(t *testing.T) {
	t.Parallel()
	mine, theirs := uuid.New(), uuid.New()
	ofMine, ofTheirs := &mine, &theirs
	in := func(mode string) member {
		return member{userID: uuid.New(), enrolled: true, groupMode: mode, groups: map[uuid.UUID]bool{mine: true}}
	}
	manager := member{userID: uuid.New(), manage: true, groupMode: GroupModeSeparate}

	tests := []struct {
		name       string
		who        member
		group      *uuid.UUID
		see, write bool
	}{
		{"separate, open discussion", in(GroupModeSeparate), nil, true, true},
		{"separate, own group", in(GroupModeSeparate), ofMine, true, true},
		{"separate, other group", in(GroupModeSeparate), ofTheirs, false, false},
		{"visible, other group", in(GroupModeVisible), ofTheirs, true, false},
		{"visible, own group", in(GroupModeVisible), ofMine, true, true},
		{"none, other group", in(GroupModeNone), ofTheirs, true, true},
		{"manager, any group", manager, ofTheirs, true, true},
	}
	for _, tc := range tests {
		if got := tc.who.canSee(tc.group); got != tc.see {
			t.Errorf("%s: canSee = %v, want %v", tc.name, got, tc.see)
		}
		replied := tc.who.checkReply(Thread{GroupID: tc.group}) == nil
		if replied != tc.write {
			t.Errorf("%s: may reply = %v, want %v", tc.name, replied, tc.write)
		}
		edited := tc.who.checkModify(Thread{GroupID: tc.group}, tc.who.userID) == nil
		if edited != tc.write {
			t.Errorf("%s: may edit own post = %v, want %v", tc.name, edited, tc.write)
		}
	}

	if f := in(GroupModeSeparate).listFilter(nil); !f.Restrict || !slices.Equal(f.VisibleGroupIDs, []uuid.UUID{mine}) {
		t.Errorf("separate filter = %+v", f)
	}
	if f := in(GroupModeVisible).listFilter(ofTheirs); f.Restrict || f.GroupID != ofTheirs {
		t.Errorf("visible filter = %+v", f)
	}
	if f := manager.listFilter(nil); f.Restrict {
		t.Errorf("manager filter = %+v", f)
	}
}

func TestMemberRules(t *testing.T) {
	t.Parallel()
	me, other := uuid.New(), uuid.New()
	manager := member{userID: me, manage: true}
	student := member{userID: me, enrolled: true}
	reader := member{userID: me}
	open := Settings{Type: TypeGeneral, AllowStudentThreads: true}

	threads := []struct {
		name     string
		who      member
		settings Settings
		want     bool
	}{
		{"manager in announcements", manager, Settings{Type: TypeAnnouncements}, true},
		{"student in general", student, open, true},
		{"student in announcements", student, Settings{Type: TypeAnnouncements, AllowStudentThreads: true}, false},
		{"student where threads are off", student, Settings{Type: TypeGeneral}, false},
		{"reader without enrolment", reader, open, false},
	}
	for _, tc := range threads {
		if got := tc.who.canCreateThread(tc.settings); got != tc.want {
			t.Errorf("%s: canCreateThread = %v, want %v", tc.name, got, tc.want)
		}
	}

	locked := Thread{Locked: true}
	code := func(err error) string {
		var denied *apperr.DeniedError
		switch {
		case err == nil:
			return ""
		case errors.As(err, &denied):
			return denied.Code
		case errors.Is(err, apperr.ErrForbidden):
			return "forbidden"
		}
		return err.Error()
	}
	checks := []struct {
		name string
		got  error
		want string
	}{
		{"student replies", student.checkReply(Thread{}), ""},
		{"student replies to locked", student.checkReply(locked), CodeThreadLocked},
		{"manager replies to locked", manager.checkReply(locked), ""},
		{"reader replies", reader.checkReply(Thread{}), "forbidden"},
		{"own", student.checkModify(Thread{}, me), ""},
		{"own when locked", student.checkModify(locked, me), CodeThreadLocked},
		{"another's", student.checkModify(Thread{}, other), "forbidden"},
		{"another's when locked", student.checkModify(locked, other), "forbidden"},
		{"manager moderates", manager.checkModify(locked, other), ""},
		{"former participant", reader.checkModify(Thread{}, me), "forbidden"},
	}
	for _, tc := range checks {
		if got := code(tc.got); got != tc.want {
			t.Errorf("%s = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestBodyHTML(t *testing.T) {
	t.Parallel()
	got, err := bodyHTML(`<p style="x" onload="y">ok</p><iframe src="//evil"></iframe>`)
	if err != nil || strings.TrimSpace(got) != "<p>ok</p>" {
		t.Errorf("bodyHTML = %q, %v", got, err)
	}
	for _, empty := range []string{"", "   ", "<p></p>", "<p> </p><br>", "<script>x</script>", "a\x00b"} {
		if _, err := bodyHTML(empty); !errors.Is(err, apperr.ErrValidation) {
			t.Errorf("bodyHTML(%q) = %v, want a validation error", empty, err)
		}
	}
}

// The forum queries stay inside the tables of this module: no join to users,
// enrollments or activities.
func TestQueriesStayInTheModule(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("../../../sql/queries/forum.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := regexp.MustCompile(`(?m)--.*$`).ReplaceAllString(string(raw), "")
	sql = strings.ReplaceAll(sql, "FOR UPDATE", "")
	own := []string{"activity_forums", "forum_threads", "forum_posts"}
	references := regexp.MustCompile(`(?i)\b(?:FROM|JOIN|INTO|UPDATE)\s+([a-z_]+)`).FindAllStringSubmatch(sql, -1)
	if len(references) < len(own) {
		t.Fatalf("found %d table references", len(references))
	}
	for _, ref := range references {
		if !slices.Contains(own, ref[1]) {
			t.Errorf("forum.sql reads or writes %q", ref[1])
		}
	}
}
