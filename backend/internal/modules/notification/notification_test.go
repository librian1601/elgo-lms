package notification

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/realtime"
	"github.com/librian1601/elgo-lms/backend/internal/platform/worker"
)

type fakeStore struct {
	items []Notification
	prefs map[uuid.UUID]map[Category]Preference
}

func newFakeStore() *fakeStore {
	return &fakeStore{prefs: make(map[uuid.UUID]map[Category]Preference)}
}

func (f *fakeStore) CreateBatch(_ context.Context, items []Notification) ([]Notification, error) {
	f.items = append(f.items, items...)
	return items, nil
}

func (f *fakeStore) List(_ context.Context, userID uuid.UUID, unreadOnly bool, cat Category, _ *listCursor, limit int) ([]Notification, error) {
	out := make([]Notification, 0)
	for i := len(f.items) - 1; i >= 0; i-- {
		n := f.items[i]
		if n.UserID != userID {
			continue
		}
		if unreadOnly && n.ReadAt != nil {
			continue
		}
		if cat != "" && n.Category != cat {
			continue
		}
		out = append(out, n)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

func (f *fakeStore) CountUnread(_ context.Context, userID uuid.UUID) (int64, error) {
	var c int64
	for _, n := range f.items {
		if n.UserID == userID && n.ReadAt == nil {
			c++
		}
	}
	return c, nil
}

func (f *fakeStore) CountUnreadByUsers(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]int64, error) {
	out := map[uuid.UUID]int64{}
	for _, uid := range userIDs {
		c, err := f.CountUnread(ctx, uid)
		if err != nil {
			return nil, err
		}
		out[uid] = c
	}
	return out, nil
}

func (f *fakeStore) MarkRead(_ context.Context, userID, notificationID uuid.UUID) (Notification, error) {
	now := time.Now().UTC()
	for i := range f.items {
		if f.items[i].ID == notificationID && f.items[i].UserID == userID {
			if f.items[i].ReadAt == nil {
				f.items[i].ReadAt = &now
			}
			return f.items[i], nil
		}
	}
	return Notification{}, apperr.ErrNotFound
}

func (f *fakeStore) MarkAllRead(_ context.Context, userID uuid.UUID) (int64, error) {
	now := time.Now().UTC()
	var updated int64
	for i := range f.items {
		if f.items[i].UserID == userID && f.items[i].ReadAt == nil {
			f.items[i].ReadAt = &now
			updated++
		}
	}
	return updated, nil
}

func (f *fakeStore) ListPreferences(_ context.Context, userID uuid.UUID) ([]Preference, error) {
	out := make([]Preference, 0)
	for _, p := range f.prefs[userID] {
		out = append(out, p)
	}
	return out, nil
}

func (f *fakeStore) ListPreferencesForUsers(_ context.Context, userIDs []uuid.UUID, category Category) (map[uuid.UUID]Preference, error) {
	out := map[uuid.UUID]Preference{}
	for _, uid := range userIDs {
		if p, ok := f.prefs[uid][category]; ok {
			out[uid] = p
		}
	}
	return out, nil
}

func (f *fakeStore) UpsertPreferences(ctx context.Context, userID uuid.UUID, items []PreferenceInput) ([]Preference, error) {
	if f.prefs[userID] == nil {
		f.prefs[userID] = map[Category]Preference{}
	}
	now := time.Now().UTC()
	for _, item := range items {
		f.prefs[userID][item.Category] = Preference{
			Category:     item.Category,
			InAppEnabled: item.InAppEnabled,
			EmailEnabled: item.EmailEnabled,
			UpdatedAt:    &now,
		}
	}
	return f.ListPreferences(ctx, userID)
}

type fakeEnqueuer struct{ jobs []worker.EnqueueOptions }

func (f *fakeEnqueuer) Enqueue(_ context.Context, opts worker.EnqueueOptions) (worker.Job, error) {
	f.jobs = append(f.jobs, opts)
	return worker.Job{ID: uuid.New(), JobType: opts.JobType}, nil
}

type fakeBroadcaster struct{ published []realtime.Message }

func (f *fakeBroadcaster) Publish(_ context.Context, room string, msg realtime.Message) error {
	msg.Room = room
	f.published = append(f.published, msg)
	return nil
}

type fakeMailer struct {
	smtpEnabled bool
	sent        []string
}

func (f *fakeMailer) IsSMTPConfigured(context.Context) (bool, error) { return f.smtpEnabled, nil }
func (f *fakeMailer) SendNotificationEmail(_ context.Context, to, _, title, _, _ string) (bool, error) {
	if !f.smtpEnabled {
		return false, nil
	}
	f.sent = append(f.sent, to+"|"+title)
	return true, nil
}

type fakeUsers struct {
	byID map[uuid.UUID]RecipientInfo
}

func (f fakeUsers) GetRecipient(_ context.Context, userID uuid.UUID) (RecipientInfo, error) {
	rec, ok := f.byID[userID]
	if !ok {
		return RecipientInfo{}, apperr.ErrNotFound
	}
	return rec, nil
}
func (f fakeUsers) ListActiveUserIDs(context.Context, int32, int32) ([]uuid.UUID, error) {
	return nil, nil
}

func TestDispatchPreferencesSelfSkipAndWorkerEmail(t *testing.T) {
	t.Parallel()

	actorID := uuid.New()
	userA := uuid.New()
	userB := uuid.New()
	store := newFakeStore()
	// userB disables in-app for grade, keeps email enabled.
	_, err := store.UpsertPreferences(t.Context(), userB, []PreferenceInput{{
		Category: CategoryGrade, InAppEnabled: false, EmailEnabled: true,
	}})
	if err != nil {
		t.Fatalf("UpsertPreferences: %v", err)
	}

	enq := &fakeEnqueuer{}
	bc := &fakeBroadcaster{}
	ml := &fakeMailer{smtpEnabled: false}
	users := fakeUsers{byID: map[uuid.UUID]RecipientInfo{
		userA: {ID: userA, Email: "a@example.edu", FullName: "Alice", Active: true},
		userB: {ID: userB, Email: "b@example.edu", FullName: "Bob", Active: true},
	}}

	svc := NewService(Dependencies{
		Store:       store,
		Broadcaster: bc,
		Enqueuer:    enq,
		Mailer:      ml,
		Users:       users,
	})

	err = svc.Dispatch(t.Context(), DispatchInput{
		RecipientIDs: []uuid.UUID{actorID, userA, userA, userB},
		ActorID:      &actorID,
		Category:     CategoryGrade,
		EventType:    "assignment.graded",
		Title:        "Essay Graded",
		Body:         "Score: 90 / 100",
		LinkURL:      "https://evil.example/phish", // must be sanitized away!
	})
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}

	// Actor skipped, userA deduped, userB skipped for in-app => only 1 in-app notification for userA.
	if len(store.items) != 1 || store.items[0].UserID != userA {
		t.Fatalf("expected 1 in-app notification for userA, got %+v", store.items)
	}
	if store.items[0].LinkURL != "" {
		t.Errorf("external URL was not stripped: %q", store.items[0].LinkURL)
	}
	if len(bc.published) != 1 || bc.published[0].Room != realtime.UserRoom(userA) || bc.published[0].Type != realtime.TypeNotificationCreated {
		t.Errorf("unexpected broadcast: %+v", bc.published)
	}
	// Both userA and userB have email_enabled=true => 2 email jobs enqueued.
	if len(enq.jobs) != 2 {
		t.Fatalf("expected 2 email jobs, got %d", len(enq.jobs))
	}

	// Worker execution with SMTP disabled => graceful no-op (no error, 0 emails sent).
	payloadBytes, err := json.Marshal(enq.jobs[0].Payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	resRaw, err := svc.HandleSendEmailJob(t.Context(), worker.Job{Payload: payloadBytes})
	if err != nil {
		t.Fatalf("HandleSendEmailJob(smtp off) error = %v, want nil", err)
	}
	if string(resRaw) != `{"status":"skipped","reason":"smtp_disabled"}` {
		t.Errorf("unexpected result when smtp disabled: %s", resRaw)
	}
	if len(ml.sent) != 0 {
		t.Errorf("expected 0 sent emails when smtp disabled, got %d", len(ml.sent))
	}

	// Worker execution with SMTP enabled => delivers email cleanly.
	ml.smtpEnabled = true
	resRaw, err = svc.HandleSendEmailJob(t.Context(), worker.Job{Payload: payloadBytes})
	if err != nil {
		t.Fatalf("HandleSendEmailJob(smtp on) error = %v", err)
	}
	if string(resRaw) != `{"status":"sent"}` {
		t.Errorf("unexpected result when smtp enabled: %s", resRaw)
	}
	if len(ml.sent) != 1 {
		t.Errorf("expected 1 sent email, got %d", len(ml.sent))
	}

	// Cross-user isolation on MarkRead: userB cannot mark userA's notification.
	if _, err := svc.MarkRead(t.Context(), userB, store.items[0].ID); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("cross-user MarkRead err = %v, want ErrNotFound", err)
	}
}

func TestCursorSanitizeAndRoomIsolation(t *testing.T) {
	t.Parallel()

	ts := time.Date(2026, 11, 5, 14, 30, 12, 123456000, time.UTC)
	id := uuid.New()
	c := encodeCursor(ts, id)
	parsed, err := decodeCursor(c)
	if err != nil || !parsed.CreatedAt.Equal(ts) || parsed.ID != id {
		t.Fatalf("cursor round-trip failed: parsed=%+v err=%v", parsed, err)
	}
	if _, parseErr := decodeCursor("not-valid-base64!!!"); !errors.Is(parseErr, apperr.ErrValidation) {
		t.Errorf("malformed cursor err = %v, want ErrValidation", parseErr)
	}

	cases := map[string]string{
		"/courses/123":                "/courses/123",
		"/#pengumuman":                "/#pengumuman",
		"//evil.com/path":             "",
		"https://evil.com/path":       "",
		"javascript:alert(1)":         "",
		"/courses/123\r\nInject: yes": "",
		"":                            "",
	}
	for input, want := range cases {
		if got := sanitizeInternalLink(input); got != want {
			t.Errorf("sanitizeInternalLink(%q) = %q, want %q", input, got, want)
		}
	}

	// Live.ResolveRooms ALWAYS binds to user:<userID>, ignoring query params.
	uid := uuid.New()
	other := uuid.New()
	req := httptest.NewRequestWithContext(t.Context(), "GET", "/api/v1/ws/notifications?room=user:"+other.String(), nil)
	rooms, err := NewLive().ResolveRooms(t.Context(), uid, req)
	if err != nil {
		t.Fatalf("ResolveRooms: %v", err)
	}
	if len(rooms) != 1 || rooms[0] != realtime.UserRoom(uid) {
		t.Errorf("ResolveRooms = %v, want [%s]", rooms, realtime.UserRoom(uid))
	}
}
