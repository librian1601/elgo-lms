package forum

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
)

// Querier is the persistence of threads and replies.
type Querier interface {
	CreateThread(ctx context.Context, thread Thread) (Thread, error)
	GetThread(ctx context.Context, id uuid.UUID) (Thread, error)
	// LockThread serializes the writes to a thread until commit.
	LockThread(ctx context.Context, id uuid.UUID) (Thread, error)
	// ListThreads returns pinned threads first, then the latest activity.
	ListThreads(ctx context.Context, forumID uuid.UUID, filter ThreadFilter, page Page) ([]Thread, int64, error)
	UpdateThread(ctx context.Context, thread Thread) (Thread, error)
	DeleteThread(ctx context.Context, id uuid.UUID) error
	// RefreshThreadStats recounts the replies and the latest activity.
	RefreshThreadStats(ctx context.Context, threadID uuid.UUID) error

	CreatePost(ctx context.Context, post Post) (Post, error)
	GetPost(ctx context.Context, id uuid.UUID) (Post, error)
	// ListPosts returns the oldest first.
	ListPosts(ctx context.Context, threadID uuid.UUID, page Page) ([]Post, int64, error)
	UpdatePost(ctx context.Context, id uuid.UUID, bodyHTML string) (Post, error)
	DeletePost(ctx context.Context, id uuid.UUID) error
}

// Store is a Querier that can also run transactions and that creates and
// updates forums, each with its activity row, in one of them.
type Store interface {
	Querier
	InTx(ctx context.Context, fn func(Querier) error) error

	CreateForum(ctx context.Context, activity Activity, settings Settings) (Activity, Settings, error)
	UpdateForum(ctx context.Context, id uuid.UUID, changes ForumChanges) (Activity, Settings, error)
	GetSettings(ctx context.Context, forumID uuid.UUID) (Settings, error)
}

// Activities answers for the activity module.
type Activities interface {
	// View returns an activity the user may read, and whether they may manage
	// it. It is apperr.ErrNotFound if it is hidden from them.
	View(ctx context.Context, userID, activityID uuid.UUID) (Activity, bool, error)
	// AuthorizeSection checks that the user may add activities to a section.
	AuthorizeSection(ctx context.Context, actorID, courseID, sectionID uuid.UUID) error
	AnnounceCreated(ctx context.Context, activity Activity, actorID uuid.UUID)
	AnnounceUpdated(ctx context.Context, activity Activity, actorID uuid.UUID)
}

// Enrolments answers for the course module.
type Enrolments interface {
	ActivelyEnrolled(ctx context.Context, courseID, userID uuid.UUID) (bool, error)
}

// Groups answers for the course module about the groups of a course, so that
// no query of this module reads its tables.
type Groups interface {
	// GroupMode returns GroupModeNone, GroupModeSeparate or GroupModeVisible.
	GroupMode(ctx context.Context, courseID uuid.UUID) (string, error)
	// ListUserGroupIDs lists the live groups of the course the user is in.
	ListUserGroupIDs(ctx context.Context, courseID, userID uuid.UUID) ([]uuid.UUID, error)
	// GroupExists reports whether the group is a live group of the course.
	GroupExists(ctx context.Context, courseID, groupID uuid.UUID) (bool, error)
}

// Directory answers for iam. It leaves out the emails the caller of ctx may not
// see.
type Directory interface {
	Authors(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Author, error)
}

// Publisher is satisfied by *eventbus.Bus.
type Publisher interface {
	PublishAsync(ctx context.Context, event eventbus.Event) error
}

// Tickets issues the credentials that open the forum WebSocket;
// *realtime.RedisTicketStore satisfies it.
type Tickets interface {
	Issue(ctx context.Context, userID uuid.UUID) (string, error)
}

// Dependencies are what a Service works with. All are required.
type Dependencies struct {
	Store      Store
	Activities Activities
	Enrolments Enrolments
	Groups     Groups
	Directory  Directory
	Publisher  Publisher
	Tickets    Tickets
	Logger     *slog.Logger
}

// Service holds the forum business rules and permission checks.
type Service struct {
	store      Store
	activities Activities
	enrolments Enrolments
	groups     Groups
	directory  Directory
	publisher  Publisher
	tickets    Tickets
	logger     *slog.Logger
	now        func() time.Time
}

// NewService creates a Service.
func NewService(deps Dependencies) *Service {
	return &Service{
		store: deps.Store, activities: deps.Activities, enrolments: deps.Enrolments,
		groups: deps.Groups, directory: deps.Directory, publisher: deps.Publisher, tickets: deps.Tickets,
		logger: deps.Logger, now: time.Now,
	}
}

// reading is a forum opened by someone who may read it.
type reading struct {
	activity Activity
	settings Settings
	member   member
}

// read checks that the user may read the forum and tells what they are in it.
func (s *Service) read(ctx context.Context, userID, forumID uuid.UUID) (reading, error) {
	activity, manage, err := s.activities.View(ctx, userID, forumID)
	if err != nil {
		return reading{}, err
	}
	if activity.Kind != KindForum {
		return reading{}, fmt.Errorf("not a forum: %w", apperr.ErrNotFound)
	}
	settings, err := s.store.GetSettings(ctx, forumID)
	if err != nil {
		return reading{}, err
	}
	m := member{userID: userID, manage: manage}
	if !manage {
		if m.enrolled, err = s.enrolments.ActivelyEnrolled(ctx, activity.CourseID, userID); err != nil {
			return reading{}, err
		}
		if m.groupMode, err = s.groups.GroupMode(ctx, activity.CourseID); err != nil {
			return reading{}, err
		}
		if m.groupMode != GroupModeNone {
			if m.groups, err = s.memberGroups(ctx, activity.CourseID, userID); err != nil {
				return reading{}, err
			}
		}
	}
	return reading{activity: activity, settings: settings, member: m}, nil
}

func (s *Service) memberGroups(ctx context.Context, courseID, userID uuid.UUID) (map[uuid.UUID]bool, error) {
	ids, err := s.groups.ListUserGroupIDs(ctx, courseID, userID)
	if err != nil {
		return nil, err
	}
	groups := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		groups[id] = true
	}
	return groups, nil
}

// checkGroup refuses a group that is not a live group of the forum's course.
func (s *Service) checkGroup(ctx context.Context, r reading, groupID uuid.UUID) error {
	exists, err := s.groups.GroupExists(ctx, r.activity.CourseID, groupID)
	if err != nil {
		return err
	}
	if !exists {
		return apperr.Invalid("group_id", "is not a group of this course")
	}
	return nil
}

// threadGroup decides the group of a new discussion. Staff pick any group of
// the course, or none. Participants pick one of their own groups; while groups
// are in use they must, and their only group is chosen for them.
func (s *Service) threadGroup(ctx context.Context, r reading, requested *uuid.UUID) (*uuid.UUID, error) {
	m := r.member
	if requested != nil {
		if err := s.checkGroup(ctx, r, *requested); err != nil {
			return nil, err
		}
		if m.manage {
			return requested, nil
		}
		groups := m.groups
		if groups == nil {
			var err error
			if groups, err = s.memberGroups(ctx, r.activity.CourseID, m.userID); err != nil {
				return nil, err
			}
		}
		if !groups[*requested] {
			return nil, fmt.Errorf("not a member of the group: %w", apperr.ErrForbidden)
		}
		return requested, nil
	}
	if !m.grouped() {
		return nil, nil
	}
	switch len(m.groups) {
	case 0:
		return nil, apperr.Forbidden(CodeGroupMembershipRequired, "you must belong to a group of this course to start a discussion")
	case 1:
		for id := range m.groups {
			return &id, nil
		}
	}
	return nil, apperr.Invalid("group_id", "is required: choose one of your groups")
}

func view(activity Activity, settings Settings, m member) Forum {
	return Forum{
		Activity: activity, Settings: settings,
		CanManage: m.manage, CanCreateThread: m.canCreateThread(settings),
	}
}

// ---- forums ----

// CreateForum adds a forum to a section. It requires activity:manage on the
// course.
func (s *Service) CreateForum(ctx context.Context, actorID, courseID, sectionID uuid.UUID, input NewForum) (Forum, error) {
	if err := validType(input.Type); err != nil {
		return Forum{}, err
	}
	if err := s.activities.AuthorizeSection(ctx, actorID, courseID, sectionID); err != nil {
		return Forum{}, fmt.Errorf("forum.CreateForum: %w", err)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Forum{}, fmt.Errorf("forum.CreateForum: %w", err)
	}
	activity, settings, err := s.store.CreateForum(ctx, Activity{
		ID: id, CourseID: courseID, SectionID: sectionID, Kind: KindForum, Title: input.Title,
		Summary: input.Summary, IsVisible: input.IsVisible, CreatedBy: actorID,
	}, Settings{ActivityID: id, Type: input.Type, AllowStudentThreads: input.AllowStudentThreads})
	if err != nil {
		return Forum{}, fmt.Errorf("forum.CreateForum: %w", err)
	}
	s.activities.AnnounceCreated(ctx, activity, actorID)
	return view(activity, settings, member{userID: actorID, manage: true}), nil
}

// GetForum returns a forum the user may read.
func (s *Service) GetForum(ctx context.Context, userID, forumID uuid.UUID) (Forum, error) {
	r, err := s.read(ctx, userID, forumID)
	if err != nil {
		return Forum{}, fmt.Errorf("forum.GetForum: %w", err)
	}
	return view(r.activity, r.settings, r.member), nil
}

// UpdateForum changes a forum. It requires activity:manage.
func (s *Service) UpdateForum(ctx context.Context, actorID, forumID uuid.UUID, changes ForumChanges) (Forum, error) {
	r, err := s.read(ctx, actorID, forumID)
	if err != nil {
		return Forum{}, fmt.Errorf("forum.UpdateForum: %w", err)
	}
	if !r.member.manage {
		return Forum{}, fmt.Errorf("forum.UpdateForum: %w", apperr.ErrForbidden)
	}
	if changes.Type != nil {
		if err = validType(*changes.Type); err != nil {
			return Forum{}, err
		}
	}
	activity, settings, err := s.store.UpdateForum(ctx, forumID, changes)
	if err != nil {
		return Forum{}, fmt.Errorf("forum.UpdateForum: %w", err)
	}
	s.activities.AnnounceUpdated(ctx, activity, actorID)
	return view(activity, settings, r.member), nil
}

// ---- threads ----

// ListThreads returns a page of the discussions of a forum that the user may
// see, or of one group of its course.
func (s *Service) ListThreads(ctx context.Context, userID, forumID uuid.UUID, groupID *uuid.UUID, page Page) (ThreadList, error) {
	page, err := page.normalize()
	if err != nil {
		return ThreadList{}, err
	}
	r, err := s.read(ctx, userID, forumID)
	if err != nil {
		return ThreadList{}, fmt.Errorf("forum.ListThreads: %w", err)
	}
	if groupID != nil {
		if err = s.checkGroup(ctx, r, *groupID); err != nil {
			return ThreadList{}, fmt.Errorf("forum.ListThreads: %w", err)
		}
		if !r.member.canSee(groupID) {
			return ThreadList{}, fmt.Errorf("forum.ListThreads: group of others: %w", apperr.ErrForbidden)
		}
	}
	threads, total, err := s.store.ListThreads(ctx, forumID, r.member.listFilter(groupID), page)
	if err != nil {
		return ThreadList{}, fmt.Errorf("forum.ListThreads: %w", err)
	}
	views, err := s.threadViews(ctx, r.member, threads...)
	if err != nil {
		return ThreadList{}, fmt.Errorf("forum.ListThreads: %w", err)
	}
	return ThreadList{Items: views, Total: total, Page: page}, nil
}

// openThread loads a thread for someone who may read its forum and the group
// it belongs to.
func (s *Service) openThread(ctx context.Context, userID, threadID uuid.UUID) (Thread, reading, error) {
	thread, err := s.store.GetThread(ctx, threadID)
	if err != nil {
		return Thread{}, reading{}, err
	}
	r, err := s.read(ctx, userID, thread.ActivityID)
	if err != nil {
		return Thread{}, reading{}, err
	}
	if !r.member.canSee(thread.GroupID) {
		return Thread{}, reading{}, fmt.Errorf("discussion of another group: %w", apperr.ErrForbidden)
	}
	return thread, r, nil
}

// GetThread returns one discussion.
func (s *Service) GetThread(ctx context.Context, userID, threadID uuid.UUID) (ThreadView, error) {
	thread, r, err := s.openThread(ctx, userID, threadID)
	if err != nil {
		return ThreadView{}, fmt.Errorf("forum.GetThread: %w", err)
	}
	return s.threadView(ctx, r.member, thread)
}

// CreateThread starts a discussion. Announcements forums, and forums that do
// not allow student threads, take them from activity:manage only.
func (s *Service) CreateThread(ctx context.Context, actorID, forumID uuid.UUID, input NewThread) (ThreadView, error) {
	title, err := threadTitle(input.Title)
	if err != nil {
		return ThreadView{}, err
	}
	body, err := bodyHTML(input.BodyHTML)
	if err != nil {
		return ThreadView{}, err
	}
	r, err := s.read(ctx, actorID, forumID)
	if err != nil {
		return ThreadView{}, fmt.Errorf("forum.CreateThread: %w", err)
	}
	if !r.member.canCreateThread(r.settings) {
		return ThreadView{}, fmt.Errorf("forum.CreateThread: %w", apperr.ErrForbidden)
	}
	groupID, err := s.threadGroup(ctx, r, input.GroupID)
	if err != nil {
		return ThreadView{}, fmt.Errorf("forum.CreateThread: %w", err)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return ThreadView{}, fmt.Errorf("forum.CreateThread: %w", err)
	}
	thread, err := s.store.CreateThread(ctx, Thread{
		ID: id, ActivityID: forumID, AuthorID: actorID, Title: title, BodyHTML: body, GroupID: groupID,
	})
	if err != nil {
		return ThreadView{}, fmt.Errorf("forum.CreateThread: %w", err)
	}
	s.publish(ctx, ThreadCreated{s.change(thread, nil, actorID)})
	return s.threadView(ctx, r.member, thread)
}

// UpdateThread edits a discussion. Authors change their title and body while it
// is not locked; activity:manage may also pin and lock any of them.
func (s *Service) UpdateThread(ctx context.Context, actorID, threadID uuid.UUID, changes ThreadChanges) (ThreadView, error) {
	if changes.Title != nil {
		title, err := threadTitle(*changes.Title)
		if err != nil {
			return ThreadView{}, err
		}
		changes.Title = &title
	}
	if changes.BodyHTML != nil {
		body, err := bodyHTML(*changes.BodyHTML)
		if err != nil {
			return ThreadView{}, err
		}
		changes.BodyHTML = &body
	}
	_, r, err := s.openThread(ctx, actorID, threadID)
	if err != nil {
		return ThreadView{}, fmt.Errorf("forum.UpdateThread: %w", err)
	}
	if (changes.Pinned != nil || changes.Locked != nil) && !r.member.manage {
		return ThreadView{}, fmt.Errorf("forum.UpdateThread: %w", apperr.ErrForbidden)
	}
	var updated Thread
	err = s.store.InTx(ctx, func(q Querier) error {
		thread, txErr := q.LockThread(ctx, threadID)
		if txErr != nil {
			return txErr
		}
		if txErr = r.member.checkModify(thread, thread.AuthorID); txErr != nil {
			return txErr
		}
		if changes.Title != nil {
			thread.Title = *changes.Title
		}
		if changes.BodyHTML != nil {
			thread.BodyHTML = *changes.BodyHTML
		}
		if changes.Pinned != nil {
			thread.Pinned = *changes.Pinned
		}
		if changes.Locked != nil {
			thread.Locked = *changes.Locked
		}
		updated, txErr = q.UpdateThread(ctx, thread)
		return txErr
	})
	if err != nil {
		return ThreadView{}, fmt.Errorf("forum.UpdateThread: %w", err)
	}
	s.publish(ctx, ThreadUpdated{s.change(updated, nil, actorID)})
	return s.threadView(ctx, r.member, updated)
}

// DeleteThread soft deletes a discussion with its replies.
func (s *Service) DeleteThread(ctx context.Context, actorID, threadID uuid.UUID) error {
	thread, r, err := s.openThread(ctx, actorID, threadID)
	if err != nil {
		return fmt.Errorf("forum.DeleteThread: %w", err)
	}
	err = s.store.InTx(ctx, func(q Querier) error {
		locked, txErr := q.LockThread(ctx, threadID)
		if txErr != nil {
			return txErr
		}
		if txErr = r.member.checkModify(locked, locked.AuthorID); txErr != nil {
			return txErr
		}
		return q.DeleteThread(ctx, threadID)
	})
	if err != nil {
		return fmt.Errorf("forum.DeleteThread: %w", err)
	}
	s.publish(ctx, ThreadDeleted{s.change(thread, nil, actorID)})
	return nil
}

// ---- replies ----

// ListPosts returns a page of the replies of a discussion, oldest first.
func (s *Service) ListPosts(ctx context.Context, userID, threadID uuid.UUID, page Page) (PostList, error) {
	page, err := page.normalize()
	if err != nil {
		return PostList{}, err
	}
	thread, r, err := s.openThread(ctx, userID, threadID)
	if err != nil {
		return PostList{}, fmt.Errorf("forum.ListPosts: %w", err)
	}
	posts, total, err := s.store.ListPosts(ctx, threadID, page)
	if err != nil {
		return PostList{}, fmt.Errorf("forum.ListPosts: %w", err)
	}
	views, err := s.postViews(ctx, r.member, thread, posts...)
	if err != nil {
		return PostList{}, fmt.Errorf("forum.ListPosts: %w", err)
	}
	return PostList{Items: views, Total: total, Page: page}, nil
}

// CreatePost replies to a discussion, or to one of its replies.
func (s *Service) CreatePost(ctx context.Context, actorID, threadID uuid.UUID, input NewPost) (PostView, error) {
	body, err := bodyHTML(input.BodyHTML)
	if err != nil {
		return PostView{}, err
	}
	_, r, err := s.openThread(ctx, actorID, threadID)
	if err != nil {
		return PostView{}, fmt.Errorf("forum.CreatePost: %w", err)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return PostView{}, fmt.Errorf("forum.CreatePost: %w", err)
	}
	var thread Thread
	var post Post
	err = s.store.InTx(ctx, func(q Querier) (txErr error) {
		// Under the lock, so that no reply lands after the thread was locked.
		if thread, txErr = q.LockThread(ctx, threadID); txErr != nil {
			return txErr
		}
		if txErr = r.member.checkReply(thread); txErr != nil {
			return txErr
		}
		if input.ParentPostID != nil {
			if txErr = checkParent(ctx, q, threadID, *input.ParentPostID); txErr != nil {
				return txErr
			}
		}
		post, txErr = q.CreatePost(ctx, Post{
			ID: id, ThreadID: threadID, ParentPostID: input.ParentPostID, AuthorID: actorID, BodyHTML: body,
		})
		if txErr != nil {
			return txErr
		}
		return q.RefreshThreadStats(ctx, threadID)
	})
	if err != nil {
		return PostView{}, fmt.Errorf("forum.CreatePost: %w", err)
	}
	s.publish(ctx, PostCreated{s.change(thread, &post.ID, actorID)})
	return s.postView(ctx, r.member, thread, post)
}

// checkParent keeps replies one level deep and inside their thread.
func checkParent(ctx context.Context, q Querier, threadID, parentID uuid.UUID) error {
	parent, err := q.GetPost(ctx, parentID)
	switch {
	case err != nil:
		return apperr.Invalid("parent_post_id", "is not a reply of this discussion")
	case parent.ThreadID != threadID:
		return apperr.Invalid("parent_post_id", "is not a reply of this discussion")
	case parent.ParentPostID != nil:
		return apperr.Invalid("parent_post_id", "cannot be answered: replies nest one level only")
	}
	return nil
}

// changePost runs a write on a reply under the lock of its thread, after
// checking that the actor may modify it.
func (s *Service) changePost(ctx context.Context, actorID, postID uuid.UUID,
	write func(ctx context.Context, q Querier, threadID uuid.UUID) error,
) (Thread, member, error) {
	found, err := s.store.GetPost(ctx, postID)
	if err != nil {
		return Thread{}, member{}, err
	}
	_, r, err := s.openThread(ctx, actorID, found.ThreadID)
	if err != nil {
		return Thread{}, member{}, err
	}
	var thread Thread
	err = s.store.InTx(ctx, func(q Querier) (txErr error) {
		if thread, txErr = q.LockThread(ctx, found.ThreadID); txErr != nil {
			return txErr
		}
		post, txErr := q.GetPost(ctx, postID)
		if txErr != nil {
			return txErr
		}
		if txErr = r.member.checkModify(thread, post.AuthorID); txErr != nil {
			return txErr
		}
		return write(ctx, q, thread.ID)
	})
	return thread, r.member, err
}

// UpdatePost edits a reply.
func (s *Service) UpdatePost(ctx context.Context, actorID, postID uuid.UUID, rawBody string) (PostView, error) {
	body, err := bodyHTML(rawBody)
	if err != nil {
		return PostView{}, err
	}
	var updated Post
	thread, m, err := s.changePost(ctx, actorID, postID, func(ctx context.Context, q Querier, _ uuid.UUID) (txErr error) {
		updated, txErr = q.UpdatePost(ctx, postID, body)
		return txErr
	})
	if err != nil {
		return PostView{}, fmt.Errorf("forum.UpdatePost: %w", err)
	}
	s.publish(ctx, PostUpdated{s.change(thread, &updated.ID, actorID)})
	return s.postView(ctx, m, thread, updated)
}

// DeletePost soft deletes a reply. Answers to it remain.
func (s *Service) DeletePost(ctx context.Context, actorID, postID uuid.UUID) error {
	thread, _, err := s.changePost(ctx, actorID, postID, func(ctx context.Context, q Querier, threadID uuid.UUID) error {
		if txErr := q.DeletePost(ctx, postID); txErr != nil {
			return txErr
		}
		return q.RefreshThreadStats(ctx, threadID)
	})
	if err != nil {
		return fmt.Errorf("forum.DeletePost: %w", err)
	}
	s.publish(ctx, PostDeleted{s.change(thread, &postID, actorID)})
	return nil
}

// ---- realtime ----

// Ticket issues a single-use credential for the forum WebSocket to a user who
// may read the forum.
func (s *Service) Ticket(ctx context.Context, userID, forumID uuid.UUID) (string, time.Time, error) {
	if _, err := s.read(ctx, userID, forumID); err != nil {
		return "", time.Time{}, fmt.Errorf("forum.Ticket: %w", err)
	}
	issued := s.now().UTC()
	ticket, err := s.tickets.Issue(ctx, userID)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("forum.Ticket: %w", err)
	}
	return ticket, issued, nil
}

// ---- views ----

func (s *Service) threadViews(ctx context.Context, m member, threads ...Thread) ([]ThreadView, error) {
	ids := make([]uuid.UUID, len(threads))
	for i, thread := range threads {
		ids[i] = thread.AuthorID
	}
	authors, err := s.authors(ctx, ids)
	if err != nil {
		return nil, err
	}
	views := make([]ThreadView, len(threads))
	for i, thread := range threads {
		modify := m.checkModify(thread, thread.AuthorID) == nil
		views[i] = ThreadView{
			Thread: thread, Author: authors[thread.AuthorID],
			CanEdit: modify, CanDelete: modify, CanReply: m.checkReply(thread) == nil,
		}
	}
	return views, nil
}

func (s *Service) threadView(ctx context.Context, m member, thread Thread) (ThreadView, error) {
	views, err := s.threadViews(ctx, m, thread)
	if err != nil {
		return ThreadView{}, fmt.Errorf("forum: %w", err)
	}
	return views[0], nil
}

func (s *Service) postViews(ctx context.Context, m member, thread Thread, posts ...Post) ([]PostView, error) {
	ids := make([]uuid.UUID, 0, len(posts))
	for _, post := range posts {
		if post.DeletedAt == nil {
			ids = append(ids, post.AuthorID)
		}
	}
	authors, err := s.authors(ctx, ids)
	if err != nil {
		return nil, err
	}
	views := make([]PostView, len(posts))
	for i, post := range posts {
		if post.DeletedAt != nil {
			// Only its place in the discussion is left to show.
			post.AuthorID, post.BodyHTML = uuid.Nil, ""
			views[i] = PostView{Post: post}
			continue
		}
		modify := m.checkModify(thread, post.AuthorID) == nil
		views[i] = PostView{Post: post, Author: authors[post.AuthorID], CanEdit: modify, CanDelete: modify}
	}
	return views, nil
}

func (s *Service) postView(ctx context.Context, m member, thread Thread, post Post) (PostView, error) {
	views, err := s.postViews(ctx, m, thread, post)
	if err != nil {
		return PostView{}, fmt.Errorf("forum: %w", err)
	}
	return views[0], nil
}

// authors looks up each distinct id once.
func (s *Service) authors(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]*Author, error) {
	found := map[uuid.UUID]*Author{}
	if len(ids) == 0 {
		return found, nil
	}
	unique := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if _, seen := found[id]; !seen {
			found[id] = nil
			unique = append(unique, id)
		}
	}
	authors, err := s.directory.Authors(ctx, unique)
	if err != nil {
		return nil, err
	}
	for id, author := range authors {
		found[id] = &author
	}
	return found, nil
}

func (s *Service) change(thread Thread, postID *uuid.UUID, actorID uuid.UUID) Change {
	return Change{
		ForumID: thread.ActivityID, ThreadID: thread.ID, PostID: postID,
		ActorID: actorID, OccurredAt: s.now().UTC(),
	}
}

func (s *Service) publish(ctx context.Context, event eventbus.Event) {
	if err := s.publisher.PublishAsync(ctx, event); err != nil {
		s.logger.WarnContext(ctx, "publish forum event failed",
			slog.String("event", event.EventName()), slog.Any("error", err))
	}
}
