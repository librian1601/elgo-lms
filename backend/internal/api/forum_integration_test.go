package api

// Integration tests of the forum module, on the harness of
// iam_integration_test.go. Forum rows go with their activity, which the
// cleanups of newClassroom remove.

import (
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/coder/websocket"
	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/forum"
	"github.com/librian1601/elgo-lms/backend/internal/platform/realtime"
)

func forumPath(id uuid.UUID, rest ...string) string {
	return strings.Join(append([]string{"/api/v1/forums", id.String()}, rest...), "/")
}

func threadPath(id uuid.UUID, rest ...string) string {
	return strings.Join(append([]string{"/api/v1/forum-threads", id.String()}, rest...), "/")
}

func postPath(id uuid.UUID) string { return "/api/v1/forum-posts/" + id.String() }

type forumClassroom struct {
	classroom

	classmate member
}

func newForumClassroom(t *testing.T, it *integration) forumClassroom {
	t.Helper()
	c := forumClassroom{classroom: newClassroom(t, it)}
	c.classmate = it.member(t, "")
	role := generated.CourseRoleStudent
	it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: coursePath(c.course.Id, "enrollments"), token: c.admin.token,
		body: generated.CreateEnrollmentRequest{UserId: c.classmate.ID, RoleSlug: &role},
	})
	return c
}

func (it *integration) newForum(t *testing.T, c forumClassroom, request generated.CreateForumRequest) generated.Forum {
	t.Helper()
	return decode[generated.Forum](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: coursePath(c.course.Id, "sections", c.week.Id.String(), "forums"),
		token: c.teacher.token, body: request,
	}))
}

func (it *integration) newThread(t *testing.T, token string, forumID uuid.UUID, title string) generated.ForumThread {
	t.Helper()
	return decode[generated.ForumThread](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: forumPath(forumID, "threads"), token: token,
		body: generated.CreateForumThreadRequest{Title: title, BodyHtml: "<p>" + title + "</p>"},
	}))
}

func (it *integration) newPost(t *testing.T, token string, threadID uuid.UUID, parent *uuid.UUID) generated.ForumPost {
	t.Helper()
	return decode[generated.ForumPost](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: threadPath(threadID, "posts"), token: token,
		body: generated.CreateForumPostRequest{BodyHtml: "<p>reply</p>", ParentPostId: parent},
	}))
}

func TestIntegrationForumPermissionsAndModeration(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newForumClassroom(t, it)
	create := call{
		method: http.MethodPost, path: coursePath(c.course.Id, "sections", c.week.Id.String(), "forums"),
		token: c.student.token, body: generated.CreateForumRequest{Title: "Talk"},
	}
	it.expect(t, http.StatusForbidden, create)
	// Forums are created through their own endpoint only.
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPost, path: sectionActivities(c.course.Id, c.week.Id), token: c.teacher.token,
		body: map[string]string{"kind": "forum", "title": "Talk"},
	})

	general := it.newForum(t, c, generated.CreateForumRequest{Title: "Talk"})
	if general.Activity.Kind != generated.ActivityKindForum || general.ForumType != generated.ForumTypeGeneral ||
		!general.AllowStudentThreads || !general.CanManage {
		t.Fatalf("new forum = %+v", general)
	}
	seen := decode[generated.Forum](t, it.expect(t, http.StatusOK,
		call{method: http.MethodGet, path: forumPath(general.Activity.Id), token: c.student.token}))
	if seen.CanManage || !seen.CanCreateThread {
		t.Errorf("student view = %+v", seen)
	}

	// Rich text is sanitized before it is stored.
	thread := decode[generated.ForumThread](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: forumPath(general.Activity.Id, "threads"), token: c.student.token,
		body: generated.CreateForumThreadRequest{
			Title:    "Question",
			BodyHtml: `<p onclick="x()">Hi</p><script>alert(1)</script><a href="javascript:x()">y</a>`,
		},
	}))
	var stored string
	if err := it.pool.QueryRow(t.Context(), "SELECT body_html FROM forum_threads WHERE id = $1", thread.Id).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"script", "onclick", "javascript", "alert"} {
		if strings.Contains(stored, bad) || strings.Contains(thread.BodyHtml, bad) {
			t.Errorf("unsanitized %q: %q", bad, stored)
		}
	}
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPost, path: forumPath(general.Activity.Id, "threads"), token: c.student.token,
		body: generated.CreateForumThreadRequest{Title: "Empty", BodyHtml: "<script>x</script><p> </p>"},
	})

	// Outsiders hold the student role system wide, which is not enough.
	list := call{method: http.MethodGet, path: forumPath(general.Activity.Id, "threads"), token: c.outsider.token}
	it.expect(t, http.StatusForbidden, list)
	it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: threadPath(thread.Id), token: c.outsider.token})
	list.token = ""
	it.expect(t, http.StatusUnauthorized, list)

	// email_visibility hides the address from classmates, not from its owner.
	if _, err := it.pool.Exec(t.Context(), "UPDATE users SET email_visibility = 'hidden' WHERE id = $1", c.student.ID); err != nil {
		t.Fatal(err)
	}
	authorAs := func(token string) generated.ForumAuthor {
		t.Helper()
		got := decode[generated.ForumThread](t, it.expect(t, http.StatusOK,
			call{method: http.MethodGet, path: threadPath(thread.Id), token: token}))
		if got.Author == nil {
			t.Fatal("thread has no author")
		}
		return *got.Author
	}
	if author := authorAs(c.classmate.token); author.Email != nil || author.FullName == "" {
		t.Errorf("classmate sees %+v", author)
	}
	if author := authorAs(c.student.token); author.Email == nil || *author.Email != c.student.Email {
		t.Errorf("owner sees %+v", author)
	}

	// Replies nest one level only.
	reply := it.newPost(t, c.classmate.token, thread.Id, nil)
	answer := it.newPost(t, c.student.token, thread.Id, &reply.Id)
	other := it.newThread(t, c.teacher.token, general.Activity.Id, "Other")
	for name, target := range map[string]struct {
		thread, parent uuid.UUID
	}{"too deep": {thread.Id, answer.Id}, "other thread": {other.Id, reply.Id}, "unknown": {thread.Id, uuid.New()}} {
		got := it.expect(t, http.StatusBadRequest, call{
			method: http.MethodPost, path: threadPath(target.thread, "posts"), token: c.student.token,
			body: generated.CreateForumPostRequest{BodyHtml: "<p>x</p>", ParentPostId: &target.parent},
		})
		if got.status != http.StatusBadRequest {
			t.Errorf("%s = %d", name, got.status)
		}
	}

	// Only the author and moderators change a reply.
	edit := call{
		method: http.MethodPatch, path: postPath(reply.Id), token: c.student.token,
		body: generated.UpdateForumPostRequest{BodyHtml: "<p>hijacked</p>"},
	}
	it.expect(t, http.StatusForbidden, edit)
	it.expect(t, http.StatusForbidden, call{method: http.MethodDelete, path: postPath(reply.Id), token: c.student.token})
	it.expect(t, http.StatusForbidden, call{method: http.MethodDelete, path: threadPath(thread.Id), token: c.classmate.token})
	edit.token = c.classmate.token
	it.expect(t, http.StatusOK, edit)

	// Pinning and locking are for moderators.
	yes := true
	for _, change := range []generated.UpdateForumThreadRequest{{Pinned: &yes}, {Locked: &yes}} {
		it.expect(t, http.StatusForbidden, call{
			method: http.MethodPatch, path: threadPath(thread.Id), token: c.student.token, body: change,
		})
	}
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: threadPath(thread.Id), token: c.teacher.token,
		body: generated.UpdateForumThreadRequest{Pinned: &yes, Locked: &yes},
	})

	title := "Edited"
	for name, refused := range map[string]call{
		"reply": {
			method: http.MethodPost, path: threadPath(thread.Id, "posts"), token: c.classmate.token,
			body: generated.CreateForumPostRequest{BodyHtml: "<p>late</p>"},
		},
		"edit thread": {
			method: http.MethodPatch, path: threadPath(thread.Id), token: c.student.token,
			body: generated.UpdateForumThreadRequest{Title: &title},
		},
		"delete thread": {method: http.MethodDelete, path: threadPath(thread.Id), token: c.student.token},
		"edit reply":    edit,
		"delete reply":  {method: http.MethodDelete, path: postPath(reply.Id), token: c.classmate.token},
	} {
		t.Log("locked thread: " + name)
		wantCode(t, it.expect(t, http.StatusForbidden, refused), forum.CodeThreadLocked)
	}
	it.newPost(t, c.teacher.token, thread.Id, nil)

	// Pinned first, although the other thread is newer.
	threads := decode[generated.ForumThreadList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: forumPath(general.Activity.Id, "threads"), token: c.student.token,
	}))
	if threads.Total != 2 || threads.Items[0].Id != thread.Id || threads.Items[0].ReplyCount != 3 ||
		threads.Items[0].CanReply || threads.Items[0].CanEdit {
		t.Fatalf("threads = %+v", threads)
	}

	// A deleted reply with answers keeps its place, without content.
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: postPath(reply.Id), token: c.teacher.token})
	posts := func(query string) generated.ForumPostList {
		t.Helper()
		return decode[generated.ForumPostList](t, it.expect(t, http.StatusOK, call{
			method: http.MethodGet, path: threadPath(thread.Id, "posts") + query, token: c.student.token,
		}))
	}
	all := posts("")
	if all.Total != 3 || !all.Items[0].Deleted || all.Items[0].BodyHtml != "" || all.Items[0].Author != nil ||
		all.Items[1].Id != answer.Id {
		t.Fatalf("posts = %+v", all)
	}
	if page := posts("?limit=1&offset=1"); page.Total != 3 || len(page.Items) != 1 || page.Items[0].Id != answer.Id {
		t.Errorf("second page = %+v", page)
	}
	for _, bad := range []int{0, 101} {
		it.expect(t, http.StatusBadRequest, call{
			method: http.MethodGet, path: threadPath(thread.Id, "posts") + "?limit=" + strconv.Itoa(bad), token: c.student.token,
		})
	}
	got := decode[generated.ForumThread](t, it.expect(t, http.StatusOK,
		call{method: http.MethodGet, path: threadPath(thread.Id), token: c.student.token}))
	if got.ReplyCount != 2 {
		t.Errorf("reply_count = %d, want 2", got.ReplyCount)
	}

	// Authors delete their own unlocked thread.
	own := it.newThread(t, c.student.token, general.Activity.Id, "Mine")
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: threadPath(own.Id), token: c.student.token})
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: threadPath(own.Id), token: c.teacher.token})

	// A hidden forum is gone for participants.
	no := false
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: forumPath(general.Activity.Id), token: c.teacher.token,
		body: generated.UpdateForumRequest{IsVisible: &no},
	})
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: threadPath(thread.Id), token: c.student.token})
	it.expect(t, http.StatusNotFound, call{method: http.MethodPost, path: forumPath(general.Activity.Id, "ws-ticket"), token: c.student.token})

	// Once the forum is deleted its section can go, and the discussions stay.
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: activityPath(general.Activity.Id), token: c.teacher.token})
	it.expect(t, http.StatusNoContent, call{
		method: http.MethodDelete, path: coursePath(c.course.Id, "sections", c.week.Id.String()), token: c.teacher.token,
	})
	if n := it.countRows(t, "SELECT COUNT(*) FROM forum_threads WHERE id = $1", thread.Id); n != 1 {
		t.Errorf("threads = %d after deleting the section, want 1", n)
	}
}

func TestIntegrationForumStaffOnlyThreads(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newForumClassroom(t, it)
	announcements, closed := generated.ForumTypeAnnouncements, false

	for name, request := range map[string]generated.CreateForumRequest{
		"announcements":      {Title: "News", ForumType: &announcements},
		"no student threads": {Title: "Read me", AllowStudentThreads: &closed},
	} {
		t.Log(name)
		created := it.newForum(t, c, request)
		wantForbidden := call{
			method: http.MethodPost, path: forumPath(created.Activity.Id, "threads"), token: c.student.token,
			body: generated.CreateForumThreadRequest{Title: "Mine", BodyHtml: "<p>x</p>"},
		}
		it.expect(t, http.StatusForbidden, wantForbidden)
		seen := decode[generated.Forum](t, it.expect(t, http.StatusOK,
			call{method: http.MethodGet, path: forumPath(created.Activity.Id), token: c.student.token}))
		if seen.CanCreateThread {
			t.Errorf("%s: student may create threads", name)
		}
		// Students still read and reply while the thread is not locked.
		thread := it.newThread(t, c.teacher.token, created.Activity.Id, "Welcome")
		it.newPost(t, c.student.token, thread.Id, nil)
		// Outsiders neither.
		it.expect(t, http.StatusForbidden, call{
			method: http.MethodPost, path: threadPath(thread.Id, "posts"), token: c.outsider.token,
			body: generated.CreateForumPostRequest{BodyHtml: "<p>x</p>"},
		})
	}
}

func TestIntegrationForumRealtime(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newForumClassroom(t, it)
	created := it.newForum(t, c, generated.CreateForumRequest{Title: "Live"})
	forumID := created.Activity.Id
	socket := "/api/v1/ws/forums/" + forumID.String()

	it.expect(t, http.StatusForbidden, call{method: http.MethodPost, path: forumPath(forumID, "ws-ticket"), token: c.outsider.token})
	// The upgrade checks access too, whatever credential is presented.
	bearer := http.Header{"Authorization": {"Bearer " + c.outsider.token}}
	if _, status, err := it.dialExam(t, socket, bearer, realtime.Subprotocol); err == nil || status != http.StatusForbidden {
		t.Fatalf("outsider dial = %d, %v, want 403", status, err)
	}

	ticket := decode[generated.RealtimeTicket](t, it.expect(t, http.StatusOK,
		call{method: http.MethodPost, path: forumPath(forumID, "ws-ticket"), token: c.student.token}))
	if ticket.Path != socket {
		t.Fatalf("ticket path = %q", ticket.Path)
	}
	conn, status, err := it.dialExam(t, ticket.Path, http.Header{"Origin": {frontendOrigin}}, ticket.Subprotocols...)
	if err != nil {
		t.Fatalf("dial = %d: %v", status, err)
	}
	expectFrame(t, conn, realtime.TypeConnected)

	next := func(event string, threadID uuid.UUID, postID *uuid.UUID) {
		t.Helper()
		msg := expectFrame(t, conn, realtime.MessageType(event))
		got := payloadOf[forum.SocketPayload](t, msg)
		if msg.Room != realtime.ForumRoom(forumID) || got.ForumID != forumID || got.ThreadID != threadID ||
			(postID == nil) != (got.PostID == nil) || (postID != nil && *got.PostID != *postID) {
			t.Errorf("%s = %s in %q", event, msg.Payload, msg.Room)
		}
		if strings.Contains(string(msg.Payload), "<p>") {
			t.Errorf("%s carries content: %s", event, msg.Payload)
		}
	}

	thread := it.newThread(t, c.teacher.token, forumID, "Hello")
	next(forum.EventThreadCreated, thread.Id, nil)
	post := it.newPost(t, c.classmate.token, thread.Id, nil)
	next(forum.EventPostCreated, thread.Id, &post.Id)
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: postPath(post.Id), token: c.classmate.token})
	next(forum.EventPostDeleted, thread.Id, &post.Id)
	yes := true
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: threadPath(thread.Id), token: c.teacher.token,
		body: generated.UpdateForumThreadRequest{Locked: &yes},
	})
	next(forum.EventThreadUpdated, thread.Id, nil)

	if err = conn.Close(websocket.StatusNormalClosure, ""); err != nil {
		t.Logf("close: %v", err)
	}
}
