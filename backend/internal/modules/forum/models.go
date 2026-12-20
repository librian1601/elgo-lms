// Package forum owns discussion forums: the settings of forum activities, their
// threads and replies. The activity row of a forum belongs to the activity
// module, its authors to iam and enrolments to course.
package forum

import (
	"time"

	"github.com/google/uuid"
)

// KindForum is the activity kind of a forum.
const KindForum = "forum"

// Forum types.
const (
	// TypeGeneral lets participants start discussions, unless the forum says
	// otherwise.
	TypeGeneral = "general"
	// TypeAnnouncements is written by staff; participants read and reply.
	TypeAnnouncements = "announcements"
)

// CodeThreadLocked is the error code of a write refused because the thread is
// locked.
const CodeThreadLocked = "thread_locked"

// CodeGroupMembershipRequired is the error code of a discussion a participant
// may not start because they belong to no group while groups are in use.
const CodeGroupMembershipRequired = "group_membership_required"

// Group modes of a course, as the course module stores them.
const (
	GroupModeNone     = "none"
	GroupModeSeparate = "separate"
	GroupModeVisible  = "visible"
)

const (
	maxTitleLen = 200
	maxBodyLen  = 100000
	// DefaultPageSize and MaxPageSize bound the thread and reply listings.
	DefaultPageSize = 20
	MaxPageSize     = 100
)

// Activity is the part of the activities row a forum is made of. It mirrors
// activity.Activity.
type Activity struct {
	ID        uuid.UUID
	CourseID  uuid.UUID
	SectionID uuid.UUID
	Kind      string
	Title     string
	Summary   string
	Position  int32
	IsVisible bool
	CreatedBy uuid.UUID
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ActivityChanges is the partial update of the activity row of a forum.
type ActivityChanges struct {
	Title     *string
	Summary   *string
	IsVisible *bool
}

// Settings are the forum's own fields.
type Settings struct {
	ActivityID          uuid.UUID
	Type                string
	AllowStudentThreads bool
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

// Forum is a forum as one user sees it.
type Forum struct {
	Activity
	Settings  Settings
	CanManage bool
	// CanCreateThread tells whether the user may start a discussion.
	CanCreateThread bool
}

// NewForum is the input of CreateForum.
type NewForum struct {
	Title               string
	Summary             string
	IsVisible           bool
	Type                string
	AllowStudentThreads bool
}

// ForumChanges is the partial update input of UpdateForum.
type ForumChanges struct {
	ActivityChanges
	Type                *string
	AllowStudentThreads *bool
}

// Author is what other participants see of a user. Email is empty when its
// owner hides it from the caller.
type Author struct {
	ID        uuid.UUID
	FullName  string
	Email     string
	AvatarURL string
}

// Thread is a discussion with its opening post.
type Thread struct {
	ID             uuid.UUID
	ActivityID     uuid.UUID
	AuthorID       uuid.UUID
	Title          string
	BodyHTML       string
	Pinned         bool
	Locked         bool
	ReplyCount     int32
	LastActivityAt time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
	// GroupID is the group of the course the discussion belongs to; nil opens
	// it to every participant.
	GroupID *uuid.UUID
}

// ThreadFilter narrows a thread listing.
type ThreadFilter struct {
	// GroupID keeps the discussions of one group.
	GroupID *uuid.UUID
	// Restrict keeps the discussions open to everyone and those of
	// VisibleGroupIDs.
	Restrict        bool
	VisibleGroupIDs []uuid.UUID
}

// ThreadView is a thread as one user sees it.
type ThreadView struct {
	Thread
	// Author is nil when the account no longer exists.
	Author    *Author
	CanEdit   bool
	CanDelete bool
	CanReply  bool
}

// NewThread is the input of CreateThread. GroupID scopes it to a group of the
// course.
type NewThread struct {
	Title    string
	BodyHTML string
	GroupID  *uuid.UUID
}

// ThreadChanges is the partial update input of UpdateThread. Pinned and Locked
// are for moderators.
type ThreadChanges struct {
	Title    *string
	BodyHTML *string
	Pinned   *bool
	Locked   *bool
}

// Post is a reply in a thread. ParentPostID is set on the answer to a reply;
// answers cannot be answered again.
type Post struct {
	ID           uuid.UUID
	ThreadID     uuid.UUID
	ParentPostID *uuid.UUID
	AuthorID     uuid.UUID
	BodyHTML     string
	CreatedAt    time.Time
	UpdatedAt    time.Time
	DeletedAt    *time.Time
}

// PostView is a reply as one user sees it. A deleted reply that still has
// answers is listed without author and body.
type PostView struct {
	Post
	Author    *Author
	CanEdit   bool
	CanDelete bool
}

// NewPost is the input of CreatePost.
type NewPost struct {
	BodyHTML     string
	ParentPostID *uuid.UUID
}

// Page selects part of a listing.
type Page struct {
	Limit  int
	Offset int
}

// ThreadList is one page of threads and the total number of them.
type ThreadList struct {
	Items []ThreadView
	Total int64
	Page  Page
}

// PostList is one page of replies and the total number of them.
type PostList struct {
	Items []PostView
	Total int64
	Page  Page
}
