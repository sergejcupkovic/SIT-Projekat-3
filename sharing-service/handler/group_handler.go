package handler

import (
	"context"
	"errors"
	"log"
	"strings"
	"time"

	"sharing-service/domain"
	"sharing-service/middleware"

	sharingpb "stashr/proto/sharing"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type GroupStore interface {
	CreateGroup(ctx context.Context, group domain.Group) error
	SaveUserName(ctx context.Context, user domain.User) error
	ListGroups(ctx context.Context, userID string) ([]domain.Group, error)
	GetGroup(ctx context.Context, groupID, userID string) (domain.Group, error)
	ListMembers(ctx context.Context, groupID string) ([]domain.Member, error)
	AddMember(ctx context.Context, groupID, ownerID string, member domain.Member) error
	RemoveMember(ctx context.Context, groupID, ownerID, memberID string) error
}

type UserDirectory interface {
	FindByEmail(ctx context.Context, email string) (domain.User, error)
}

type GroupHandler struct {
	sharingpb.UnimplementedSharingServiceServer

	groups GroupStore
	users  UserDirectory
}

var _ sharingpb.SharingServiceServer = (*GroupHandler)(nil)

func NewGroupHandler(groups GroupStore, users UserDirectory) *GroupHandler {
	return &GroupHandler{groups: groups, users: users}
}

func (h *GroupHandler) CreateGroup(ctx context.Context, req *sharingpb.CreateGroupRequest) (*sharingpb.GroupInfo, error) {
	caller, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(req.GetName())
	if err := validateGroupName(name); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	group := domain.Group{
		ID:         uuid.NewString(),
		Name:       name,
		OwnerID:    caller.ID,
		OwnerEmail: caller.Email,
		CreatedAt:  now(),
	}
	if err := h.groups.CreateGroup(ctx, group); err != nil {
		return nil, groupError(ctx, "create group", err)
	}
	setCreated(ctx)
	return toGroupInfo(group, caller.ID), nil
}

func (h *GroupHandler) ListMyGroups(ctx context.Context, _ *sharingpb.ListMyGroupsRequest) (*sharingpb.ListMyGroupsResponse, error) {
	caller, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	groups, err := h.groups.ListGroups(ctx, caller.ID)
	if err != nil {
		return nil, groupError(ctx, "list groups", err)
	}

	resp := &sharingpb.ListMyGroupsResponse{Groups: make([]*sharingpb.GroupInfo, 0, len(groups))}
	for _, group := range groups {
		resp.Groups = append(resp.Groups, toGroupInfo(group, caller.ID))
	}
	return resp, nil
}

func (h *GroupHandler) GetGroup(ctx context.Context, req *sharingpb.GetGroupRequest) (*sharingpb.GroupDetails, error) {
	caller, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	group, err := h.findGroup(ctx, req.GetGroupId(), caller.ID)
	if err != nil {
		return nil, err
	}
	members, err := h.groups.ListMembers(ctx, group.ID)
	if err != nil {
		return nil, groupError(ctx, "list members", err)
	}

	group = h.withOwnerName(ctx, group)
	group.MemberCount = len(members)
	resp := &sharingpb.GroupDetails{
		Group:   toGroupInfo(group, caller.ID),
		Members: make([]*sharingpb.GroupMember, 0, len(members)),
	}
	for _, member := range members {
		resp.Members = append(resp.Members, toGroupMember(member))
	}
	return resp, nil
}

func (h *GroupHandler) AddMember(ctx context.Context, req *sharingpb.AddMemberRequest) (*sharingpb.GroupMember, error) {
	caller, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	email := normalizeEmail(req.GetEmail())
	if err := validateEmail(email); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	group, err := h.findOwnedGroup(ctx, req.GetGroupId(), caller.ID)
	if err != nil {
		return nil, err
	}

	user, err := h.users.FindByEmail(ctx, email)
	if err != nil {
		return nil, userLookupError(err)
	}
	if user.ID == caller.ID {
		return nil, status.Error(codes.AlreadyExists, "You own this group, so you do not need to be added")
	}

	member := domain.Member{User: user, AddedAt: now()}
	if err := h.groups.AddMember(ctx, group.ID, caller.ID, member); err != nil {
		return nil, groupError(ctx, "add member", err)
	}
	setCreated(ctx)
	return toGroupMember(member), nil
}

func (h *GroupHandler) RemoveMember(ctx context.Context, req *sharingpb.RemoveMemberRequest) (*sharingpb.RemoveMemberResponse, error) {
	caller, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	if !userIDRegex.MatchString(req.GetUserId()) {
		return nil, status.Error(codes.InvalidArgument, "Invalid user ID")
	}
	group, err := h.findOwnedGroup(ctx, req.GetGroupId(), caller.ID)
	if err != nil {
		return nil, err
	}
	if err := h.groups.RemoveMember(ctx, group.ID, caller.ID, req.GetUserId()); err != nil {
		return nil, groupError(ctx, "remove member", err)
	}
	return &sharingpb.RemoveMemberResponse{Message: "Member removed"}, nil
}

func (h *GroupHandler) withOwnerName(ctx context.Context, group domain.Group) domain.Group {
	if group.OwnerFirstName != "" {
		return group
	}
	owner, err := h.users.FindByEmail(ctx, group.OwnerEmail)
	if err != nil || owner.ID != group.OwnerID {
		log.Printf("owner name of group %s not found: %v", group.ID, err)
		return group
	}
	if err := h.groups.SaveUserName(ctx, owner); err != nil {
		log.Printf("save owner name: %v", err)
	}
	group.OwnerFirstName = owner.FirstName
	group.OwnerLastName = owner.LastName
	return group
}

func (h *GroupHandler) findGroup(ctx context.Context, groupID, callerID string) (domain.Group, error) {
	if !groupIDRegex.MatchString(groupID) {
		return domain.Group{}, status.Error(codes.InvalidArgument, "Invalid group ID")
	}
	group, err := h.groups.GetGroup(ctx, groupID, callerID)
	if err != nil {
		return domain.Group{}, groupError(ctx, "get group", err)
	}
	return group, nil
}

func (h *GroupHandler) findOwnedGroup(ctx context.Context, groupID, callerID string) (domain.Group, error) {
	group, err := h.findGroup(ctx, groupID, callerID)
	if err != nil {
		return domain.Group{}, err
	}
	if group.OwnerID != callerID {
		return domain.Group{}, groupError(ctx, "check owner", domain.ErrNotOwner)
	}
	return group, nil
}

func callerFrom(ctx context.Context) (middleware.Caller, error) {
	caller, ok := middleware.CallerFrom(ctx)
	if !ok {
		return middleware.Caller{}, status.Error(codes.Unauthenticated, "Missing user identity")
	}
	return caller, nil
}

func groupError(ctx context.Context, action string, err error) error {
	switch {
	case errors.Is(err, domain.ErrGroupNotFound):
		return status.Error(codes.NotFound, "Group not found")
	case errors.Is(err, domain.ErrNotOwner):
		return status.Error(codes.PermissionDenied, "Only the group owner can manage its members")
	case errors.Is(err, domain.ErrAlreadyMember):
		return status.Error(codes.AlreadyExists, "This user is already a member of the group")
	case errors.Is(err, domain.ErrMemberNotFound):
		return status.Error(codes.NotFound, "This user is not a member of the group")
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, "Request cancelled")
	}
	log.Printf("%s: %v", action, err)
	if errors.Is(err, domain.ErrUnavailable) {
		_ = grpc.SetTrailer(ctx, metadata.Pairs("grpc-retry-pushback-ms", "-1"))
		return status.Error(codes.Unavailable, "Groups are temporarily unavailable, please try again shortly.")
	}
	return status.Error(codes.Internal, "Could not complete the group operation")
}

func userLookupError(err error) error {
	switch status.Code(err) {
	case codes.NotFound:
		return status.Error(codes.NotFound, "There is no verified user with this email address")
	case codes.InvalidArgument, codes.Unauthenticated, codes.PermissionDenied, codes.Canceled:
		return err
	}
	log.Printf("user lookup: %v", err)
	return status.Error(codes.Unavailable, "Could not check this user with the Users service. Nobody was added, please try again.")
}

func setCreated(ctx context.Context) {
	if err := grpc.SetHeader(ctx, metadata.Pairs("x-http-code", "201")); err != nil {
		log.Printf("failed to set x-http-code header: %v", err)
	}
}

func now() time.Time {
	return time.Now().UTC().Truncate(time.Millisecond)
}

func toGroupInfo(group domain.Group, callerID string) *sharingpb.GroupInfo {
	return &sharingpb.GroupInfo{
		Id:             group.ID,
		Name:           group.Name,
		OwnerId:        group.OwnerID,
		OwnerEmail:     group.OwnerEmail,
		OwnerFirstName: group.OwnerFirstName,
		OwnerLastName:  group.OwnerLastName,
		IsOwner:        group.OwnerID == callerID,
		MemberCount:    int32(group.MemberCount),
		CreatedAt:      timestamppb.New(group.CreatedAt),
	}
}

func toGroupMember(member domain.Member) *sharingpb.GroupMember {
	return &sharingpb.GroupMember{
		UserId:    member.ID,
		Email:     member.Email,
		FirstName: member.FirstName,
		LastName:  member.LastName,
		AddedAt:   timestamppb.New(member.AddedAt),
	}
}
