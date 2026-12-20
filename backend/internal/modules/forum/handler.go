package forum

import (
	"context"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
	"github.com/librian1601/elgo-lms/backend/internal/platform/realtime"
)

// Handler implements the forum operations of generated.StrictServerInterface.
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

// CreateForum implements generated.StrictServerInterface.
func (h *Handler) CreateForum(ctx context.Context, request generated.CreateForumRequestObject) (generated.CreateForumResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	input := NewForum{
		Title: body.Title, Summary: valueOr(body.Summary, ""), IsVisible: valueOr(body.IsVisible, true),
		Type:                string(valueOr(body.ForumType, generated.ForumTypeGeneral)),
		AllowStudentThreads: valueOr(body.AllowStudentThreads, true),
	}
	created, err := h.service.CreateForum(ctx, actorID, request.CourseId, request.SectionId, input)
	if err != nil {
		return nil, err
	}
	return generated.CreateForum201JSONResponse(forumResponse(created)), nil
}

// GetForum implements generated.StrictServerInterface.
func (h *Handler) GetForum(ctx context.Context, request generated.GetForumRequestObject) (generated.GetForumResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	found, err := h.service.GetForum(ctx, userID, request.Id)
	if err != nil {
		return nil, err
	}
	return generated.GetForum200JSONResponse(forumResponse(found)), nil
}

// UpdateForum implements generated.StrictServerInterface.
func (h *Handler) UpdateForum(ctx context.Context, request generated.UpdateForumRequestObject) (generated.UpdateForumResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	updated, err := h.service.UpdateForum(ctx, actorID, request.Id, ForumChanges{
		ActivityChanges: ActivityChanges{Title: body.Title, Summary: body.Summary, IsVisible: body.IsVisible},
		Type:            (*string)(body.ForumType), AllowStudentThreads: body.AllowStudentThreads,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateForum200JSONResponse(forumResponse(updated)), nil
}

// ListForumThreads implements generated.StrictServerInterface.
func (h *Handler) ListForumThreads(ctx context.Context, request generated.ListForumThreadsRequestObject) (generated.ListForumThreadsResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	list, err := h.service.ListThreads(ctx, userID, request.Id, request.Params.GroupId,
		pageOf(request.Params.Limit, request.Params.Offset))
	if err != nil {
		return nil, err
	}
	items := make([]generated.ForumThread, len(list.Items))
	for i, item := range list.Items {
		items[i] = threadResponse(item)
	}
	return generated.ListForumThreads200JSONResponse{
		Items: items, Total: list.Total, Limit: list.Page.Limit, Offset: list.Page.Offset,
	}, nil
}

// CreateForumThread implements generated.StrictServerInterface.
func (h *Handler) CreateForumThread(ctx context.Context, request generated.CreateForumThreadRequestObject) (generated.CreateForumThreadResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	created, err := h.service.CreateThread(ctx, actorID, request.Id,
		NewThread{Title: request.Body.Title, BodyHTML: request.Body.BodyHtml, GroupID: request.Body.GroupId})
	if err != nil {
		return nil, err
	}
	return generated.CreateForumThread201JSONResponse(threadResponse(created)), nil
}

// GetForumThread implements generated.StrictServerInterface.
func (h *Handler) GetForumThread(ctx context.Context, request generated.GetForumThreadRequestObject) (generated.GetForumThreadResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	found, err := h.service.GetThread(ctx, userID, request.Id)
	if err != nil {
		return nil, err
	}
	return generated.GetForumThread200JSONResponse(threadResponse(found)), nil
}

// UpdateForumThread implements generated.StrictServerInterface.
func (h *Handler) UpdateForumThread(ctx context.Context, request generated.UpdateForumThreadRequestObject) (generated.UpdateForumThreadResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	updated, err := h.service.UpdateThread(ctx, actorID, request.Id, ThreadChanges{
		Title: body.Title, BodyHTML: body.BodyHtml, Pinned: body.Pinned, Locked: body.Locked,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateForumThread200JSONResponse(threadResponse(updated)), nil
}

// DeleteForumThread implements generated.StrictServerInterface.
func (h *Handler) DeleteForumThread(ctx context.Context, request generated.DeleteForumThreadRequestObject) (generated.DeleteForumThreadResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.service.DeleteThread(ctx, actorID, request.Id); err != nil {
		return nil, err
	}
	return generated.DeleteForumThread204Response{}, nil
}

// ListForumPosts implements generated.StrictServerInterface.
func (h *Handler) ListForumPosts(ctx context.Context, request generated.ListForumPostsRequestObject) (generated.ListForumPostsResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	list, err := h.service.ListPosts(ctx, userID, request.Id, pageOf(request.Params.Limit, request.Params.Offset))
	if err != nil {
		return nil, err
	}
	items := make([]generated.ForumPost, len(list.Items))
	for i, item := range list.Items {
		items[i] = postResponse(item)
	}
	return generated.ListForumPosts200JSONResponse{
		Items: items, Total: list.Total, Limit: list.Page.Limit, Offset: list.Page.Offset,
	}, nil
}

// CreateForumPost implements generated.StrictServerInterface.
func (h *Handler) CreateForumPost(ctx context.Context, request generated.CreateForumPostRequestObject) (generated.CreateForumPostResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	created, err := h.service.CreatePost(ctx, actorID, request.Id,
		NewPost{BodyHTML: request.Body.BodyHtml, ParentPostID: request.Body.ParentPostId})
	if err != nil {
		return nil, err
	}
	return generated.CreateForumPost201JSONResponse(postResponse(created)), nil
}

// UpdateForumPost implements generated.StrictServerInterface.
func (h *Handler) UpdateForumPost(ctx context.Context, request generated.UpdateForumPostRequestObject) (generated.UpdateForumPostResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	updated, err := h.service.UpdatePost(ctx, actorID, request.Id, request.Body.BodyHtml)
	if err != nil {
		return nil, err
	}
	return generated.UpdateForumPost200JSONResponse(postResponse(updated)), nil
}

// DeleteForumPost implements generated.StrictServerInterface.
func (h *Handler) DeleteForumPost(ctx context.Context, request generated.DeleteForumPostRequestObject) (generated.DeleteForumPostResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.service.DeletePost(ctx, actorID, request.Id); err != nil {
		return nil, err
	}
	return generated.DeleteForumPost204Response{}, nil
}

// IssueForumTicket implements generated.StrictServerInterface.
func (h *Handler) IssueForumTicket(ctx context.Context, request generated.IssueForumTicketRequestObject) (generated.IssueForumTicketResponseObject, error) {
	userID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	ticket, issuedAt, err := h.service.Ticket(ctx, userID, request.Id)
	if err != nil {
		return nil, err
	}
	return generated.IssueForumTicket200JSONResponse{
		Ticket: ticket, ExpiresAt: issuedAt.Add(realtime.TicketTTL), Path: socketPath(request.Id),
		Subprotocols: []string{realtime.Subprotocol, realtime.TicketSubprotocolPrefix + ticket},
	}, nil
}

// ---- conversions ----

func valueOr[T any](value *T, fallback T) T {
	if value == nil {
		return fallback
	}
	return *value
}

func optional(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

// pageOf reads the paging parameters. An explicit limit of 0 is out of range,
// not the default.
func pageOf(limit, offset *int) Page {
	page := Page{Limit: valueOr(limit, DefaultPageSize), Offset: valueOr(offset, 0)}
	if limit != nil && *limit == 0 {
		page.Limit = -1
	}
	return page
}

func forumResponse(f Forum) generated.Forum {
	return generated.Forum{
		Activity: generated.Activity{
			Id: f.ID, CourseId: f.CourseID, SectionId: f.SectionID, Kind: generated.ActivityKind(f.Kind),
			Title: f.Title, Summary: f.Summary, Position: int(f.Position), IsVisible: f.IsVisible,
			CreatedAt: f.CreatedAt, UpdatedAt: f.UpdatedAt,
		},
		ForumType:           generated.ForumType(f.Settings.Type),
		AllowStudentThreads: f.Settings.AllowStudentThreads,
		CanManage:           f.CanManage,
		CanCreateThread:     f.CanCreateThread,
	}
}

func authorResponse(author *Author) *generated.ForumAuthor {
	if author == nil {
		return nil
	}
	return &generated.ForumAuthor{
		Id: author.ID, FullName: author.FullName,
		Email: optional(author.Email), AvatarUrl: optional(author.AvatarURL),
	}
}

func threadResponse(t ThreadView) generated.ForumThread {
	return generated.ForumThread{
		Id: t.ID, ForumId: t.ActivityID, Title: t.Title, BodyHtml: t.BodyHTML, Pinned: t.Pinned,
		Locked: t.Locked, ReplyCount: int(t.ReplyCount), LastActivityAt: t.LastActivityAt,
		CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt, Author: authorResponse(t.Author),
		GroupId: t.GroupID, CanEdit: t.CanEdit, CanDelete: t.CanDelete, CanReply: t.CanReply,
	}
}

func postResponse(p PostView) generated.ForumPost {
	return generated.ForumPost{
		Id: p.ID, ThreadId: p.ThreadID, ParentPostId: p.ParentPostID, BodyHtml: p.BodyHTML,
		Deleted: p.DeletedAt != nil, Author: authorResponse(p.Author),
		CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt, CanEdit: p.CanEdit, CanDelete: p.CanDelete,
	}
}
