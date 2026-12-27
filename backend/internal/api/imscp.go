package api

// Adapters giving modules/imscp access to activities, and the route that serves
// the files of content packages.

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/modules/imscp"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgserve"
)

// MountPackages registers the files of interactive content packages. The route
// stays outside /api/v1, api/openapi.yaml and the Bearer middleware: the
// handler takes nothing but the launch token in the path.
func MountPackages(router chi.Router, packages http.Handler) {
	router.Method(http.MethodGet, pkgserve.Route, packages)
	router.Method(http.MethodHead, pkgserve.Route, packages)
}

// ImscpActivities adapts *activity.Service to imscp.Activities.
type ImscpActivities struct {
	activities *activity.Service
}

var _ imscp.Activities = ImscpActivities{}

// NewImscpActivities creates an ImscpActivities.
func NewImscpActivities(activities *activity.Service) ImscpActivities {
	return ImscpActivities{activities: activities}
}

// View implements imscp.Activities.
func (a ImscpActivities) View(ctx context.Context, userID, activityID uuid.UUID) (imscp.Activity, bool, error) {
	found, manage, err := a.activities.View(ctx, userID, activityID)
	return imscp.Activity(found), manage, err
}

// Find implements imscp.Activities.
func (a ImscpActivities) Find(ctx context.Context, activityID uuid.UUID) (imscp.Activity, error) {
	found, err := a.activities.Find(ctx, activityID)
	return imscp.Activity(found), err
}

// AuthorizeSection implements imscp.Activities.
func (a ImscpActivities) AuthorizeSection(ctx context.Context, actorID, courseID, sectionID uuid.UUID) error {
	return a.activities.AuthorizeSection(ctx, actorID, courseID, sectionID)
}

// AnnounceCreated implements imscp.Activities.
func (a ImscpActivities) AnnounceCreated(ctx context.Context, created imscp.Activity, actorID uuid.UUID) {
	a.activities.AnnounceCreated(ctx, activity.Activity(created), actorID)
}

// AnnounceUpdated implements imscp.Activities.
func (a ImscpActivities) AnnounceUpdated(ctx context.Context, updated imscp.Activity, actorID uuid.UUID) {
	a.activities.AnnounceUpdated(ctx, activity.Activity(updated), actorID)
}

// ImscpActivityWriter adapts *activity.Repository to imscp.ActivityWriter.
type ImscpActivityWriter struct {
	activities *activity.Repository
}

var _ imscp.ActivityWriter = ImscpActivityWriter{}

// NewImscpActivityWriter creates an ImscpActivityWriter.
func NewImscpActivityWriter(activities *activity.Repository) ImscpActivityWriter {
	return ImscpActivityWriter{activities: activities}
}

// CreateActivity implements imscp.ActivityWriter.
func (w ImscpActivityWriter) CreateActivity(ctx context.Context, tx pgx.Tx, a imscp.Activity) (imscp.Activity, error) {
	created, err := w.activities.CreateInTx(ctx, tx, activity.Activity(a))
	return imscp.Activity(created), err
}

// UpdateActivity implements imscp.ActivityWriter.
func (w ImscpActivityWriter) UpdateActivity(ctx context.Context, tx pgx.Tx, id uuid.UUID, changes imscp.ActivityChanges) (imscp.Activity, error) {
	updated, err := w.activities.UpdateInTx(ctx, tx, id, activity.Changes{
		Title: changes.Title, Summary: changes.Summary, IsVisible: changes.IsVisible,
	})
	return imscp.Activity(updated), err
}
