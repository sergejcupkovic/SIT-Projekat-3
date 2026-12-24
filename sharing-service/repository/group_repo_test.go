package repository

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"sharing-service/domain"

	"github.com/google/uuid"
)

func TestGroupRepository(t *testing.T) {
	uri := os.Getenv("NEO4J_TEST_URI")
	if uri == "" {
		t.Skip("NEO4J_TEST_URI is not set")
	}
	ctx := context.Background()
	repo, err := NewGroupRepository(uri, "neo4j", os.Getenv("NEO4J_TEST_PASSWORD"))
	if err != nil {
		t.Fatal(err)
	}
	owner, member, stranger := uuid.NewString(), uuid.NewString(), uuid.NewString()
	group := domain.Group{ID: uuid.NewString(), Name: "Team", OwnerID: owner, OwnerEmail: "owner@example.com", CreatedAt: time.Now().UTC().Truncate(time.Millisecond)}
	t.Cleanup(func() {
		_, _ = repo.write(ctx, "MATCH (n) WHERE n.id IN $ids DETACH DELETE n", map[string]any{"ids": []string{owner, member, stranger, group.ID}})
		_ = repo.Close(ctx)
	})
	if err := repo.EnsureSchema(ctx); err != nil {
		t.Fatal(err)
	}

	added := domain.Member{User: domain.User{ID: member, Email: "member@example.com", FirstName: "Ana", LastName: "Test"}, AddedAt: group.CreatedAt}
	if err := repo.CreateGroup(ctx, group); err != nil {
		t.Fatal(err)
	}
	if err := repo.AddMember(ctx, group.ID, stranger, added); !errors.Is(err, domain.ErrGroupNotFound) {
		t.Errorf("a stranger added a member: %v", err)
	}
	if err := repo.AddMember(ctx, group.ID, owner, added); err != nil {
		t.Fatal(err)
	}
	if err := repo.AddMember(ctx, group.ID, owner, added); !errors.Is(err, domain.ErrAlreadyMember) {
		t.Errorf("second add: %v", err)
	}

	for user, want := range map[string]int{owner: 1, member: 1, stranger: 0} {
		groups, err := repo.ListGroups(ctx, user)
		if err != nil || len(groups) != want {
			t.Errorf("listed %d groups, want %d (%v)", len(groups), want, err)
		}
		found, err := repo.GetGroup(ctx, group.ID, user)
		if want == 0 {
			if !errors.Is(err, domain.ErrGroupNotFound) {
				t.Errorf("stranger opened the group: %v", err)
			}
		} else if err != nil || found.OwnerID != owner || found.MemberCount != 1 || !found.CreatedAt.Equal(group.CreatedAt) {
			t.Errorf("got %+v (%v)", found, err)
		}
	}

	if err := repo.SaveUserName(ctx, domain.User{ID: owner, FirstName: "Olga", LastName: "Test"}); err != nil {
		t.Fatal(err)
	}
	if found, err := repo.GetGroup(ctx, group.ID, member); err != nil || found.OwnerFirstName != "Olga" || found.OwnerLastName != "Test" {
		t.Errorf("owner name not saved: %+v (%v)", found, err)
	}

	if members, err := repo.ListMembers(ctx, group.ID); err != nil || len(members) != 1 || members[0].User != added.User {
		t.Errorf("members %+v (%v)", members, err)
	}
	if err := repo.RemoveMember(ctx, group.ID, member, member); !errors.Is(err, domain.ErrMemberNotFound) {
		t.Errorf("a member removed a member: %v", err)
	}
	if err := repo.RemoveMember(ctx, group.ID, owner, member); err != nil {
		t.Errorf("owner could not remove: %v", err)
	}
	if groups, err := repo.ListGroups(ctx, member); err != nil || len(groups) != 0 {
		t.Errorf("removed member still lists %d groups (%v)", len(groups), err)
	}
}
