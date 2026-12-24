package handler

import (
	"context"
	"strings"
	"testing"

	"sharing-service/domain"
	"sharing-service/middleware"

	sharingpb "stashr/proto/sharing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	ownerID    = "aaaaaaaaaaaaaaaaaaaaaaaa"
	memberID   = "bbbbbbbbbbbbbbbbbbbbbbbb"
	strangerID = "cccccccccccccccccccccccc"
	newUserID  = "dddddddddddddddddddddddd"
	groupID    = "11111111-1111-4111-8111-111111111111"
	otherGroup = "22222222-2222-4222-8222-222222222222"
)

type fakeStore struct {
	group   domain.Group
	members map[string]domain.Member
}

func (f *fakeStore) CreateGroup(_ context.Context, group domain.Group) error {
	f.group = group
	return nil
}

func (f *fakeStore) SaveUserName(_ context.Context, user domain.User) error {
	f.group.OwnerFirstName, f.group.OwnerLastName = user.FirstName, user.LastName
	return nil
}

func (f *fakeStore) ListGroups(_ context.Context, userID string) ([]domain.Group, error) {
	if group, err := f.GetGroup(context.Background(), f.group.ID, userID); err == nil {
		return []domain.Group{group}, nil
	}
	return nil, nil
}

func (f *fakeStore) GetGroup(_ context.Context, id, userID string) (domain.Group, error) {
	_, isMember := f.members[userID]
	if id != f.group.ID || (f.group.OwnerID != userID && !isMember) {
		return domain.Group{}, domain.ErrGroupNotFound
	}
	return f.group, nil
}

func (f *fakeStore) ListMembers(context.Context, string) ([]domain.Member, error) {
	members := []domain.Member{}
	for _, m := range f.members {
		members = append(members, m)
	}
	return members, nil
}

func (f *fakeStore) AddMember(_ context.Context, _, _ string, member domain.Member) error {
	if _, ok := f.members[member.ID]; ok {
		return domain.ErrAlreadyMember
	}
	f.members[member.ID] = member
	return nil
}

func (f *fakeStore) RemoveMember(_ context.Context, _, _, id string) error {
	if _, ok := f.members[id]; !ok {
		return domain.ErrMemberNotFound
	}
	delete(f.members, id)
	return nil
}

type fakeDirectory struct {
	users map[string]string
	err   error
	calls int
}

func (f *fakeDirectory) FindByEmail(_ context.Context, email string) (domain.User, error) {
	f.calls++
	if f.err != nil {
		return domain.User{}, f.err
	}
	id, ok := f.users[email]
	if !ok {
		return domain.User{}, status.Error(codes.NotFound, "User not found")
	}
	return domain.User{ID: id, Email: email, FirstName: "Ana", LastName: "Test"}, nil
}

func setup() (*GroupHandler, *fakeStore, *fakeDirectory) {
	store := &fakeStore{
		group:   domain.Group{ID: groupID, Name: "Team", OwnerID: ownerID, OwnerEmail: "owner@example.com"},
		members: map[string]domain.Member{memberID: {User: domain.User{ID: memberID}}},
	}
	directory := &fakeDirectory{users: map[string]string{
		"owner@example.com":  ownerID,
		"member@example.com": memberID,
		"new@example.com":    newUserID,
	}}
	return NewGroupHandler(store, directory), store, directory
}

func as(userID string) context.Context {
	return middleware.WithCaller(context.Background(), middleware.Caller{ID: userID, Email: "caller@example.com"})
}

func TestCreateGroup(t *testing.T) {
	tests := []struct {
		name  string
		group string
		want  codes.Code
	}{
		{"valid", "  Projekat 3 (tim) ", codes.OK},
		{"unicode", "Породица", codes.OK},
		{"longest", strings.Repeat("š", 100), codes.OK},
		{"empty", "   ", codes.InvalidArgument},
		{"too long", strings.Repeat("a", 101), codes.InvalidArgument},
		{"markup", "<b>Team</b>", codes.InvalidArgument},
		{"only punctuation", "...", codes.InvalidArgument},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h, store, _ := setup()
			resp, err := h.CreateGroup(as(strangerID), &sharingpb.CreateGroupRequest{Name: tc.group})
			if status.Code(err) != tc.want {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
			if tc.want != codes.OK {
				return
			}
			if !resp.GetIsOwner() || store.group.OwnerID != strangerID {
				t.Error("the caller should own the new group")
			}
			if resp.GetName() != strings.TrimSpace(tc.group) {
				t.Errorf("name %q was not trimmed", resp.GetName())
			}
			if !groupIDRegex.MatchString(resp.GetId()) {
				t.Errorf("generated ID %q does not pass our own check", resp.GetId())
			}
		})
	}
}

func TestGetGroupAccess(t *testing.T) {
	h, _, _ := setup()
	for user, want := range map[string]codes.Code{ownerID: codes.OK, memberID: codes.OK, strangerID: codes.NotFound} {
		resp, err := h.GetGroup(as(user), &sharingpb.GetGroupRequest{GroupId: groupID})
		if status.Code(err) != want {
			t.Errorf("user %s: got %v, want %v", user, err, want)
		}
		if err == nil && resp.GetGroup().GetIsOwner() != (user == ownerID) {
			t.Errorf("user %s: wrong isOwner", user)
		}
	}
}

func TestOwnerNameIsLookedUpOnce(t *testing.T) {
	h, _, directory := setup()
	req := &sharingpb.GetGroupRequest{GroupId: groupID}

	directory.err = status.Error(codes.Unavailable, "down")
	resp, err := h.GetGroup(as(memberID), req)
	if err != nil || resp.GetGroup().GetOwnerFirstName() != "" {
		t.Fatalf("the group should open without a name: %v, %v", resp, err)
	}

	directory.err = nil
	for range 2 {
		resp, err = h.GetGroup(as(memberID), req)
		if err != nil || resp.GetGroup().GetOwnerFirstName() != "Ana" || resp.GetGroup().GetOwnerLastName() != "Test" {
			t.Fatalf("got %v, %v", resp, err)
		}
	}
	if directory.calls != 2 {
		t.Errorf("looked up %d times, want 2", directory.calls)
	}
}

func TestAddMember(t *testing.T) {
	tests := []struct {
		name    string
		caller  string
		group   string
		email   string
		want    codes.Code
		lookups int
	}{
		{"owner adds a user", ownerID, groupID, " New@Example.com ", codes.OK, 1},
		{"already a member", ownerID, groupID, "member@example.com", codes.AlreadyExists, 1},
		{"owner adds themselves", ownerID, groupID, "owner@example.com", codes.AlreadyExists, 1},
		{"unknown email", ownerID, groupID, "nobody@example.com", codes.NotFound, 1},
		{"malformed email", ownerID, groupID, "nobody", codes.InvalidArgument, 0},
		{"member is not the owner", memberID, groupID, "new@example.com", codes.PermissionDenied, 0},
		{"stranger", strangerID, groupID, "new@example.com", codes.NotFound, 0},
		{"unknown group", ownerID, otherGroup, "new@example.com", codes.NotFound, 0},
		{"malformed group ID", ownerID, "1", "new@example.com", codes.InvalidArgument, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h, store, directory := setup()
			_, err := h.AddMember(as(tc.caller), &sharingpb.AddMemberRequest{GroupId: tc.group, Email: tc.email})
			if status.Code(err) != tc.want {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
			if _, added := store.members[newUserID]; added != (tc.want == codes.OK) {
				t.Errorf("new user added: %v", added)
			}
			if directory.calls != tc.lookups {
				t.Errorf("looked up %d users, want %d", directory.calls, tc.lookups)
			}
		})
	}
}

func TestAddMemberWithoutUsersService(t *testing.T) {
	h, store, directory := setup()
	directory.err = status.Error(codes.DeadlineExceeded, "timeout")
	_, err := h.AddMember(as(ownerID), &sharingpb.AddMemberRequest{GroupId: groupID, Email: "new@example.com"})
	if status.Code(err) != codes.Unavailable {
		t.Errorf("got %v, want Unavailable", err)
	}
	if len(store.members) != 1 {
		t.Error("nobody should have been added")
	}
}

func TestRemoveMember(t *testing.T) {
	tests := []struct {
		name   string
		caller string
		user   string
		want   codes.Code
	}{
		{"owner", ownerID, memberID, codes.OK},
		{"not a member", ownerID, newUserID, codes.NotFound},
		{"malformed user ID", ownerID, "x", codes.InvalidArgument},
		{"member is not the owner", memberID, memberID, codes.PermissionDenied},
		{"stranger", strangerID, memberID, codes.NotFound},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h, store, _ := setup()
			_, err := h.RemoveMember(as(tc.caller), &sharingpb.RemoveMemberRequest{GroupId: groupID, UserId: tc.user})
			if status.Code(err) != tc.want {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
			if _, stays := store.members[memberID]; stays != (tc.want != codes.OK) {
				t.Errorf("member still in the group: %v", stays)
			}
		})
	}
}
