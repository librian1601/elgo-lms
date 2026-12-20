package course

import (
	"context"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// ListCourseGroups implements generated.StrictServerInterface.
func (h *Handler) ListCourseGroups(ctx context.Context, request generated.ListCourseGroupsRequestObject) (generated.ListCourseGroupsResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	listing, err := h.service.ListGroups(ctx, actorID, request.CourseId)
	if err != nil {
		return nil, err
	}
	items := make([]generated.CourseGroup, len(listing.Groups))
	for i, group := range listing.Groups {
		items[i] = groupResponse(group)
	}
	return generated.ListCourseGroups200JSONResponse{
		Items: items, GroupMode: generated.CourseGroupMode(listing.GroupMode), CanManage: listing.CanManage,
	}, nil
}

// CreateCourseGroup implements generated.StrictServerInterface.
func (h *Handler) CreateCourseGroup(ctx context.Context, request generated.CreateCourseGroupRequestObject) (generated.CreateCourseGroupResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	created, err := h.service.CreateGroup(ctx, actorID, request.CourseId, NewGroup{
		Name: body.Name, IDNumber: body.IdNumber, Description: valueOr(body.Description, ""),
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateCourseGroup201JSONResponse(groupResponse(created)), nil
}

// UpdateCourseGroup implements generated.StrictServerInterface.
func (h *Handler) UpdateCourseGroup(ctx context.Context, request generated.UpdateCourseGroupRequestObject) (generated.UpdateCourseGroupResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	idNumber, setIDNumber, err := optional("id_number", body.IdNumber)
	if err != nil {
		return nil, err
	}
	updated, err := h.service.UpdateGroup(ctx, actorID, request.CourseId, request.GroupId, GroupChanges{
		Name: body.Name, SetIDNumber: setIDNumber, IDNumber: idNumber, Description: body.Description,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateCourseGroup200JSONResponse(groupResponse(updated)), nil
}

// DeleteCourseGroup implements generated.StrictServerInterface.
func (h *Handler) DeleteCourseGroup(ctx context.Context, request generated.DeleteCourseGroupRequestObject) (generated.DeleteCourseGroupResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.service.DeleteGroup(ctx, actorID, request.CourseId, request.GroupId); err != nil {
		return nil, err
	}
	return generated.DeleteCourseGroup204Response{}, nil
}

// ListCourseGroupMembers implements generated.StrictServerInterface.
func (h *Handler) ListCourseGroupMembers(ctx context.Context, request generated.ListCourseGroupMembersRequestObject) (generated.ListCourseGroupMembersResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	members, err := h.service.ListGroupMembers(ctx, actorID, request.CourseId, request.GroupId)
	if err != nil {
		return nil, err
	}
	items := make([]generated.CourseGroupMember, len(members))
	for i, member := range members {
		item := generated.CourseGroupMember{UserId: member.UserID, AddedAt: member.AddedAt}
		if member.RoleSlug != "" {
			role := generated.CourseRole(member.RoleSlug)
			item.RoleSlug = &role
		}
		if member.User != nil {
			user := participantResponse(*member.User)
			item.User = &user
		}
		items[i] = item
	}
	return generated.ListCourseGroupMembers200JSONResponse{Items: items}, nil
}

// AddCourseGroupMembers implements generated.StrictServerInterface.
func (h *Handler) AddCourseGroupMembers(ctx context.Context, request generated.AddCourseGroupMembersRequestObject) (generated.AddCourseGroupMembersResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	group, err := h.service.AddGroupMembers(ctx, actorID, request.CourseId, request.GroupId, request.Body.UserIds)
	if err != nil {
		return nil, err
	}
	return generated.AddCourseGroupMembers200JSONResponse(groupResponse(group)), nil
}

// RemoveCourseGroupMember implements generated.StrictServerInterface.
func (h *Handler) RemoveCourseGroupMember(ctx context.Context, request generated.RemoveCourseGroupMemberRequestObject) (generated.RemoveCourseGroupMemberResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err = h.service.RemoveGroupMember(ctx, actorID, request.CourseId, request.GroupId, request.UserId); err != nil {
		return nil, err
	}
	return generated.RemoveCourseGroupMember204Response{}, nil
}

// AutoAssignCourseGroups implements generated.StrictServerInterface.
func (h *Handler) AutoAssignCourseGroups(ctx context.Context, request generated.AutoAssignCourseGroupsRequestObject) (generated.AutoAssignCourseGroupsResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	if body == nil {
		return nil, apperr.ErrValidation
	}
	result, err := h.service.AutoAssignGroups(ctx, actorID, request.CourseId, AutoAssign{
		NamePrefix: body.NamePrefix, GroupCount: body.GroupCount,
		OnlyUngrouped: valueOr(body.OnlyUngrouped, true), DryRun: valueOr(body.DryRun, false),
	})
	if err != nil {
		return nil, err
	}
	groups := make([]generated.AutoAssignedCourseGroup, len(result.Groups))
	for i, group := range result.Groups {
		members := make([]generated.Participant, len(group.Members))
		for j, member := range group.Members {
			members[j] = participantResponse(member)
		}
		groups[i] = generated.AutoAssignedCourseGroup{Name: group.Name, Members: members}
		if group.ID != uuid.Nil {
			id := group.ID
			groups[i].Id = &id
		}
	}
	return generated.AutoAssignCourseGroups200JSONResponse{
		DryRun: result.DryRun, AssignedCount: result.AssignedCount, Groups: groups,
	}, nil
}

func groupResponse(g Group) generated.CourseGroup {
	return generated.CourseGroup{
		Id: g.ID, CourseId: g.CourseID, Name: g.Name, IdNumber: g.IDNumber, Description: g.Description,
		MemberCount: g.MemberCount, IsMember: g.IsMember, CreatedBy: g.CreatedBy,
		CreatedAt: g.CreatedAt, UpdatedAt: g.UpdatedAt,
	}
}

// participantResponse leaves out the email iam withheld from the caller.
func participantResponse(p Participant) generated.Participant {
	return generated.Participant{
		Id: p.ID, Username: p.Username, FullName: p.FullName,
		Email: optionalString(p.Email), AvatarUrl: optionalString(p.AvatarURL),
	}
}
