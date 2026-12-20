package attendance

import (
	"bytes"
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/oapi-codegen/nullable"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// Handler implements the attendance operations of generated.StrictServerInterface.
type Handler struct {
	service *Service
}

// NewHandler creates a Handler.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func caller(ctx context.Context) (uuid.UUID, error) {
	userID, ok := authctx.UserID(ctx)
	if !ok {
		return uuid.Nil, apperr.ErrUnauthorized
	}
	return userID, nil
}

// CreateAttendance implements generated.StrictServerInterface.
func (h *Handler) CreateAttendance(ctx context.Context, request generated.CreateAttendanceRequestObject) (generated.CreateAttendanceResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	created, err := h.service.CreateAttendance(ctx, actorID, request.CourseId, request.SectionId, NewAttendance{
		Title:     body.Title,
		Summary:   valueOr(body.Summary, ""),
		IsVisible: valueOr(body.IsVisible, true),
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateAttendance201JSONResponse(attendanceActivityResponse(created)), nil
}

// GetAttendance implements generated.StrictServerInterface.
func (h *Handler) GetAttendance(ctx context.Context, request generated.GetAttendanceRequestObject) (generated.GetAttendanceResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	found, err := h.service.GetAttendance(ctx, userID, request.ActivityId)
	if err != nil {
		return nil, err
	}
	return generated.GetAttendance200JSONResponse(attendanceActivityResponse(found)), nil
}

// UpdateAttendance implements generated.StrictServerInterface.
func (h *Handler) UpdateAttendance(ctx context.Context, request generated.UpdateAttendanceRequestObject) (generated.UpdateAttendanceResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	updated, err := h.service.UpdateAttendance(ctx, actorID, request.ActivityId, ActivityChanges{
		Title: body.Title, Summary: body.Summary, IsVisible: body.IsVisible,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateAttendance200JSONResponse(attendanceActivityResponse(updated)), nil
}

// ListAttendanceSessions implements generated.StrictServerInterface.
func (h *Handler) ListAttendanceSessions(ctx context.Context, request generated.ListAttendanceSessionsRequestObject) (generated.ListAttendanceSessionsResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	list, err := h.service.ListSessions(ctx, userID, request.ActivityId)
	if err != nil {
		return nil, err
	}
	items := make([]generated.AttendanceSession, len(list.Items))
	for i, s := range list.Items {
		items[i] = sessionResponse(s)
	}
	return generated.ListAttendanceSessions200JSONResponse{
		Items: items, CanManage: list.CanManage,
	}, nil
}

// CreateAttendanceSession implements generated.StrictServerInterface.
func (h *Handler) CreateAttendanceSession(ctx context.Context, request generated.CreateAttendanceSessionRequestObject) (generated.CreateAttendanceSessionResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	code, err := nullableString(body.SelfMarkCode)
	if err != nil {
		return nil, err
	}
	created, err := h.service.CreateSession(ctx, actorID, request.ActivityId, NewSession{
		Title:         valueOr(body.Title, ""),
		Description:   valueOr(body.Description, ""),
		StartsAt:      body.StartsAt,
		EndsAt:        body.EndsAt,
		AllowSelfMark: valueOr(body.AllowSelfMark, false),
		SelfMarkCode:  code,
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateAttendanceSession201JSONResponse(sessionResponse(created)), nil
}

// GetAttendanceSession implements generated.StrictServerInterface.
func (h *Handler) GetAttendanceSession(ctx context.Context, request generated.GetAttendanceSessionRequestObject) (generated.GetAttendanceSessionResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	found, err := h.service.GetSession(ctx, userID, request.SessionId)
	if err != nil {
		return nil, err
	}
	return generated.GetAttendanceSession200JSONResponse(sessionResponse(found)), nil
}

// UpdateAttendanceSession implements generated.StrictServerInterface.
func (h *Handler) UpdateAttendanceSession(ctx context.Context, request generated.UpdateAttendanceSessionRequestObject) (generated.UpdateAttendanceSessionResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	code, err := optionalString(body.SelfMarkCode)
	if err != nil {
		return nil, err
	}
	updated, err := h.service.UpdateSession(ctx, actorID, request.SessionId, SessionChanges{
		Title:         body.Title,
		Description:   body.Description,
		StartsAt:      body.StartsAt,
		EndsAt:        body.EndsAt,
		AllowSelfMark: body.AllowSelfMark,
		SelfMarkCode:  code,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateAttendanceSession200JSONResponse(sessionResponse(updated)), nil
}

// DeleteAttendanceSession implements generated.StrictServerInterface.
func (h *Handler) DeleteAttendanceSession(ctx context.Context, request generated.DeleteAttendanceSessionRequestObject) (generated.DeleteAttendanceSessionResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.service.DeleteSession(ctx, actorID, request.SessionId); err != nil {
		return nil, err
	}
	return generated.DeleteAttendanceSession204Response{}, nil
}

// ListAttendanceSessionRecords implements generated.StrictServerInterface.
func (h *Handler) ListAttendanceSessionRecords(ctx context.Context, request generated.ListAttendanceSessionRecordsRequestObject) (generated.ListAttendanceSessionRecordsResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	found, err := h.service.ListSessionRecords(ctx, actorID, request.SessionId, request.Params.GroupId)
	if err != nil {
		return nil, err
	}
	return generated.ListAttendanceSessionRecords200JSONResponse(sessionRecordsResponse(found)), nil
}

// PutAttendanceSessionRecords implements generated.StrictServerInterface.
func (h *Handler) PutAttendanceSessionRecords(ctx context.Context, request generated.PutAttendanceSessionRecordsRequestObject) (generated.PutAttendanceSessionRecordsResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	inputs := make([]RecordInput, len(body.Records))
	for i, item := range body.Records {
		inputs[i] = RecordInput{
			UserID:  item.UserId,
			Status:  string(item.Status),
			Remarks: valueOr(item.Remarks, ""),
		}
	}
	updated, err := h.service.PutSessionRecords(ctx, actorID, request.SessionId, inputs)
	if err != nil {
		return nil, err
	}
	return generated.PutAttendanceSessionRecords200JSONResponse(sessionRecordsResponse(updated)), nil
}

// SelfMarkAttendance implements generated.StrictServerInterface.
func (h *Handler) SelfMarkAttendance(ctx context.Context, request generated.SelfMarkAttendanceRequestObject) (generated.SelfMarkAttendanceResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	var code string
	if request.Body != nil && request.Body.Code != nil {
		code = *request.Body.Code
	}
	rec, err := h.service.SelfMark(ctx, userID, request.SessionId, code)
	if err != nil {
		return nil, err
	}
	return generated.SelfMarkAttendance200JSONResponse(recordResponse(rec)), nil
}

// GetAttendanceSummary implements generated.StrictServerInterface.
func (h *Handler) GetAttendanceSummary(ctx context.Context, request generated.GetAttendanceSummaryRequestObject) (generated.GetAttendanceSummaryResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	summary, err := h.service.GetSummary(ctx, userID, request.ActivityId, request.Params.GroupId)
	if err != nil {
		return nil, err
	}
	students := make([]generated.AttendanceStudentSummary, len(summary.Students))
	for i, st := range summary.Students {
		item := generated.AttendanceStudentSummary{
			UserId:         st.UserID,
			FullName:       st.FullName,
			Username:       st.Username,
			PresentCount:   st.PresentCount,
			LateCount:      st.LateCount,
			ExcusedCount:   st.ExcusedCount,
			AbsentCount:    st.AbsentCount,
			UnmarkedCount:  st.UnmarkedCount,
			AttendanceRate: st.AttendanceRate,
		}
		if st.Email != "" {
			email := st.Email
			item.Email = &email
		}
		if st.AvatarURL != "" {
			avatar := st.AvatarURL
			item.AvatarUrl = &avatar
		}
		students[i] = item
	}
	return generated.GetAttendanceSummary200JSONResponse{
		ActivityId:    summary.ActivityID,
		TotalSessions: summary.TotalSessions,
		CanManage:     summary.CanManage,
		Students:      students,
	}, nil
}

// ExportAttendanceCsv implements generated.StrictServerInterface.
func (h *Handler) ExportAttendanceCsv(ctx context.Context, request generated.ExportAttendanceCsvRequestObject) (generated.ExportAttendanceCsvResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	export, err := h.service.ExportCSV(ctx, actorID, request.ActivityId, request.Params.GroupId)
	if err != nil {
		return nil, err
	}
	disposition := storage.ContentDisposition(export.Filename)
	cache := "private, no-store"
	return generated.ExportAttendanceCsv200TextcsvCharsetUtf8Response{
		Body:          bytes.NewReader(export.Content),
		ContentLength: int64(len(export.Content)),
		Headers: generated.ExportAttendanceCsv200ResponseHeaders{
			ContentDisposition: &disposition,
			CacheControl:       &cache,
		},
	}, nil
}

func attendanceActivityResponse(a AttendanceActivity) generated.AttendanceActivity {
	return generated.AttendanceActivity{
		Activity: generated.Activity{
			Id:        a.Activity.ID,
			CourseId:  a.Activity.CourseID,
			SectionId: a.Activity.SectionID,
			Kind:      generated.ActivityKind(a.Activity.Kind),
			Title:     a.Activity.Title,
			Summary:   a.Activity.Summary,
			Position:  int(a.Activity.Position),
			IsVisible: a.Activity.IsVisible,
			CreatedAt: a.Activity.CreatedAt,
			UpdatedAt: a.Activity.UpdatedAt,
		},
		CanManage: a.CanManage,
	}
}

func sessionResponse(s SessionView) generated.AttendanceSession {
	out := generated.AttendanceSession{
		Id:                s.ID,
		ActivityId:        s.ActivityID,
		Title:             s.Title,
		Description:       s.Description,
		StartsAt:          s.StartsAt,
		EndsAt:            s.EndsAt,
		AllowSelfMark:     s.AllowSelfMark,
		RequiresCode:      s.RequiresCode,
		SelfMarkCode:      stringPtrToNullable(s.VisibleCode),
		IsOpenForSelfMark: s.IsOpenForSelfMark,
		CreatedAt:         s.CreatedAt,
		UpdatedAt:         s.UpdatedAt,
	}
	if s.MyRecord != nil {
		rec := recordResponse(*s.MyRecord)
		out.MyRecord = &rec
	}
	if s.Counts != nil {
		out.Counts = &generated.AttendanceSessionCounts{
			Present:     s.Counts.Present,
			Late:        s.Counts.Late,
			Excused:     s.Counts.Excused,
			Absent:      s.Counts.Absent,
			TotalMarked: s.Counts.TotalMarked,
		}
	}
	return out
}

func recordResponse(r Record) generated.AttendanceRecord {
	return generated.AttendanceRecord{
		Id:         r.ID,
		SessionId:  r.SessionID,
		UserId:     r.UserID,
		Status:     generated.AttendanceStatus(r.Status),
		Remarks:    r.Remarks,
		MarkedBy:   r.MarkedBy,
		MarkedAt:   r.MarkedAt,
		SelfMarked: r.SelfMarked,
	}
}

func sessionRecordsResponse(v SessionRecordsView) generated.AttendanceSessionRecords {
	items := make([]generated.AttendanceRosterEntry, len(v.Items))
	for i, entry := range v.Items {
		item := generated.AttendanceRosterEntry{
			UserId:     entry.UserID,
			FullName:   entry.FullName,
			Username:   entry.Username,
			Remarks:    entry.Remarks,
			MarkedBy:   uuidPtrToNullable(entry.MarkedBy),
			MarkedAt:   timePtrToNullable(entry.MarkedAt),
			SelfMarked: entry.SelfMarked,
		}
		if entry.Email != "" {
			email := entry.Email
			item.Email = &email
		}
		if entry.AvatarURL != "" {
			avatar := entry.AvatarURL
			item.AvatarUrl = &avatar
		}
		if entry.Status != nil {
			st := generated.AttendanceStatus(*entry.Status)
			item.Status = &st
		}
		items[i] = item
	}
	return generated.AttendanceSessionRecords{
		Session: sessionResponse(v.Session),
		Items:   items,
	}
}

func valueOr[T any](p *T, fallback T) T {
	if p == nil {
		return fallback
	}
	return *p
}

func nullableString(n nullable.Nullable[string]) (*string, error) {
	if !n.IsSpecified() || n.IsNull() {
		return nil, nil
	}
	v, err := n.Get()
	if err != nil {
		return nil, fmt.Errorf("attendance: %w: %w", apperr.ErrValidation, err)
	}
	return &v, nil
}

func optionalString(n nullable.Nullable[string]) (OptionalString, error) {
	if !n.IsSpecified() {
		return OptionalString{}, nil
	}
	if n.IsNull() {
		return OptionalString{Set: true, Value: nil}, nil
	}
	v, err := n.Get()
	if err != nil {
		return OptionalString{}, fmt.Errorf("attendance: %w: %w", apperr.ErrValidation, err)
	}
	return OptionalString{Set: true, Value: &v}, nil
}

func stringPtrToNullable(s *string) nullable.Nullable[string] {
	if s == nil {
		return nullable.NewNullNullable[string]()
	}
	return nullable.NewNullableWithValue(*s)
}

func uuidPtrToNullable(id *uuid.UUID) nullable.Nullable[uuid.UUID] {
	if id == nil {
		return nullable.NewNullNullable[uuid.UUID]()
	}
	return nullable.NewNullableWithValue(*id)
}

func timePtrToNullable(t *time.Time) nullable.Nullable[time.Time] {
	if t == nil {
		return nullable.NewNullNullable[time.Time]()
	}
	return nullable.NewNullableWithValue(t.UTC())
}
