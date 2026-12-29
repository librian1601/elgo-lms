package api

import (
	"context"
	"log/slog"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/modules/course"
	"github.com/librian1601/elgo-lms/backend/internal/modules/forum"
	"github.com/librian1601/elgo-lms/backend/internal/modules/iam"
	"github.com/librian1601/elgo-lms/backend/internal/modules/notification"
	"github.com/librian1601/elgo-lms/backend/internal/modules/site"
)

// NotificationModules collects the owning modules wired into notification.Service
// via narrow port adapters (zero cross-module SQL joins).
type NotificationModules struct {
	Store        notification.Store
	Broadcaster  notification.Broadcaster
	Tickets      notification.TicketIssuer
	Enqueuer     notification.JobEnqueuer
	IAMService   *iam.Service
	IAMRepo      *iam.Repository
	CourseRepo   *course.Repository
	ActivityRepo *activity.Repository
	ForumRepo    *forum.Repository
	SiteService  *site.Service
	SiteRepo     *site.Repository
	Logger       *slog.Logger
}

// NewNotificationDeps adapts NotificationModules into notification.Dependencies.
func NewNotificationDeps(m NotificationModules) notification.Dependencies {
	var mailerPort notification.Mailer
	if m.IAMService != nil {
		mailerPort = m.IAMService
	}
	var users notification.UserDirectory
	if m.IAMService != nil && m.IAMRepo != nil {
		users = notificationUserAdapter{svc: m.IAMService, repo: m.IAMRepo}
	}
	var courses notification.CourseReader
	if m.CourseRepo != nil {
		courses = notificationCourseAdapter{repo: m.CourseRepo}
	}
	var forums notification.ForumReader
	if m.ForumRepo != nil && m.ActivityRepo != nil {
		forums = notificationForumAdapter{forums: m.ForumRepo, activities: m.ActivityRepo}
	}
	var portal notification.SitePortalReader
	if m.SiteRepo != nil && m.SiteService != nil {
		portal = notificationPortalAdapter{svc: m.SiteService, repo: m.SiteRepo}
	}
	return notification.Dependencies{
		Store:       m.Store,
		Broadcaster: m.Broadcaster,
		Tickets:     m.Tickets,
		Enqueuer:    m.Enqueuer,
		Mailer:      mailerPort,
		Users:       users,
		Courses:     courses,
		Forums:      forums,
		Portal:      portal,
		Logger:      m.Logger,
	}
}

type notificationUserAdapter struct {
	svc  *iam.Service
	repo *iam.Repository
}

func (a notificationUserAdapter) GetRecipient(ctx context.Context, userID uuid.UUID) (notification.RecipientInfo, error) {
	rec, err := a.svc.GetNotificationRecipient(ctx, userID)
	if err != nil {
		return notification.RecipientInfo{}, err
	}
	return notification.RecipientInfo{
		ID:       rec.ID,
		Email:    rec.Email,
		FullName: rec.FullName,
		Active:   rec.Active,
	}, nil
}

func (a notificationUserAdapter) ListActiveUserIDs(ctx context.Context, limit, offset int32) ([]uuid.UUID, error) {
	return a.repo.ListActiveUserIDsForNotifications(ctx, limit, offset)
}

type notificationCourseAdapter struct{ repo *course.Repository }

func (a notificationCourseAdapter) GetCourseTitle(ctx context.Context, courseID uuid.UUID) (string, error) {
	c, err := a.repo.GetCourse(ctx, courseID)
	if err != nil {
		return "", err
	}
	return c.Title, nil
}

func (a notificationCourseAdapter) ListActiveStudentIDs(ctx context.Context, courseID uuid.UUID) ([]uuid.UUID, error) {
	return a.repo.ListActiveStudentIDs(ctx, courseID)
}

func (a notificationCourseAdapter) ListActiveParticipantIDs(ctx context.Context, courseID uuid.UUID) ([]uuid.UUID, error) {
	return a.repo.ListActiveCourseParticipantIDs(ctx, courseID)
}

func (a notificationCourseAdapter) ListGroupMemberIDs(ctx context.Context, courseID, groupID uuid.UUID) ([]uuid.UUID, error) {
	return a.repo.ListGroupMemberIDs(ctx, courseID, groupID)
}

type notificationForumAdapter struct {
	forums     *forum.Repository
	activities *activity.Repository
}

func (a notificationForumAdapter) GetThreadInfo(ctx context.Context, forumID, threadID uuid.UUID) (notification.ForumThreadInfo, error) {
	act, err := a.activities.GetActivity(ctx, forumID)
	if err != nil {
		return notification.ForumThreadInfo{}, err
	}
	info, err := a.forums.GetThreadNotificationInfo(ctx, forumID, threadID)
	if err != nil {
		return notification.ForumThreadInfo{}, err
	}
	return notification.ForumThreadInfo{
		CourseID:    act.CourseID,
		ForumID:     info.ForumID,
		ForumTitle:  act.Title,
		ForumType:   info.ForumType,
		ThreadID:    info.ThreadID,
		ThreadTitle: info.ThreadTitle,
		GroupID:     info.GroupID,
	}, nil
}

type notificationPortalAdapter struct {
	svc  *site.Service
	repo *site.Repository
}

func (a notificationPortalAdapter) GetAnnouncement(ctx context.Context, id uuid.UUID) (notification.PortalAnnouncementInfo, error) {
	item, err := a.repo.GetAnnouncementByID(ctx, id)
	if err != nil {
		return notification.PortalAnnouncementInfo{}, err
	}
	return notification.PortalAnnouncementInfo{
		ID:        item.ID,
		Title:     item.Title,
		BodyHTML:  item.BodyHTML,
		Published: item.Published,
	}, nil
}

func (a notificationPortalAdapter) GetAgendaItem(ctx context.Context, id uuid.UUID) (notification.PortalAgendaInfo, error) {
	item, err := a.repo.GetAgendaItemByID(ctx, id)
	if err != nil {
		return notification.PortalAgendaInfo{}, err
	}
	return notification.PortalAgendaInfo{
		ID:          item.ID,
		Title:       item.Title,
		Description: item.Description,
		Location:    item.Location,
		Published:   item.Published,
	}, nil
}

func (a notificationPortalAdapter) DefaultLocale(ctx context.Context) string {
	settings, err := a.svc.Get(ctx)
	if err != nil {
		return string(site.LocaleID)
	}
	return string(settings.DefaultLocale)
}
