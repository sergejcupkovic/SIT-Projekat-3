package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"sharing-service/domain"

	"github.com/neo4j/neo4j-go-driver/v6/neo4j"
	"github.com/neo4j/neo4j-go-driver/v6/neo4j/config"
)

const queryTimeout = 5 * time.Second

const (
	groupColumns = `
g.id AS id, g.name AS name, g.createdAt AS createdAt,
o.id AS ownerId, o.email AS ownerEmail, o.firstName AS ownerFirstName, o.lastName AS ownerLastName,
COUNT { (g)<-[:MEMBER_OF]-() } AS memberCount`

	createGroupQuery = `
MERGE (o:User {id: $ownerId})
SET o.email = $ownerEmail
CREATE (o)-[:OWNS]->(g:Group {id: $groupId, name: $name, createdAt: $createdAt})`

	saveUserNameQuery = `
MATCH (u:User {id: $userId})
SET u.firstName = $firstName, u.lastName = $lastName`

	listGroupsQuery = `
MATCH (:User {id: $userId})-[:OWNS|MEMBER_OF]->(g:Group)
MATCH (g)<-[:OWNS]-(o:User)
RETURN ` + groupColumns + `
ORDER BY createdAt DESC, id`

	getGroupQuery = `
MATCH (g:Group {id: $groupId})<-[:OWNS]-(o:User)
WHERE o.id = $userId OR EXISTS { (:User {id: $userId})-[:MEMBER_OF]->(g) }
RETURN ` + groupColumns

	listMembersQuery = `
MATCH (m:User)-[r:MEMBER_OF]->(:Group {id: $groupId})
RETURN m.id AS id, m.email AS email, m.firstName AS firstName, m.lastName AS lastName, r.addedAt AS addedAt
ORDER BY addedAt, id`

	addMemberQuery = `
MATCH (:User {id: $ownerId})-[:OWNS]->(g:Group {id: $groupId})
MERGE (m:User {id: $memberId})
SET m.email = $email, m.firstName = $firstName, m.lastName = $lastName
MERGE (m)-[r:MEMBER_OF]->(g)
ON CREATE SET r.addedAt = $addedAt
RETURN g.id AS id`

	removeMemberQuery = `
MATCH (:User {id: $ownerId})-[:OWNS]->(g:Group {id: $groupId})<-[r:MEMBER_OF]-(:User {id: $memberId})
DELETE r`
)

var schemaQueries = []string{
	"CREATE CONSTRAINT user_id_unique IF NOT EXISTS FOR (u:User) REQUIRE u.id IS UNIQUE",
	"CREATE CONSTRAINT group_id_unique IF NOT EXISTS FOR (g:Group) REQUIRE g.id IS UNIQUE",
}

type GroupRepository struct {
	driver neo4j.Driver
}

func NewGroupRepository(uri, user, password string) (*GroupRepository, error) {
	driver, err := neo4j.NewDriver(uri, neo4j.BasicAuth(user, password, ""), func(c *config.Config) {
		c.SocketConnectTimeout = 3 * time.Second
		c.ConnectionAcquisitionTimeout = queryTimeout
		c.MaxTransactionRetryTime = queryTimeout
	})
	if err != nil {
		return nil, err
	}
	return &GroupRepository{driver: driver}, nil
}

func (r *GroupRepository) Close(ctx context.Context) error {
	return r.driver.Close(ctx)
}

func (r *GroupRepository) EnsureSchema(ctx context.Context) error {
	for _, query := range schemaQueries {
		if _, err := r.write(ctx, query, nil); err != nil {
			return err
		}
	}
	return nil
}

func (r *GroupRepository) CreateGroup(ctx context.Context, group domain.Group) error {
	_, err := r.write(ctx, createGroupQuery, map[string]any{
		"ownerId":    group.OwnerID,
		"ownerEmail": group.OwnerEmail,
		"groupId":    group.ID,
		"name":       group.Name,
		"createdAt":  group.CreatedAt,
	})
	return err
}

func (r *GroupRepository) SaveUserName(ctx context.Context, user domain.User) error {
	_, err := r.write(ctx, saveUserNameQuery, map[string]any{
		"userId":    user.ID,
		"firstName": user.FirstName,
		"lastName":  user.LastName,
	})
	return err
}

func (r *GroupRepository) ListGroups(ctx context.Context, userID string) ([]domain.Group, error) {
	result, err := r.read(ctx, listGroupsQuery, map[string]any{"userId": userID})
	if err != nil {
		return nil, err
	}
	groups := make([]domain.Group, 0, len(result.Records))
	for _, record := range result.Records {
		groups = append(groups, toGroup(record.AsMap()))
	}
	return groups, nil
}

func (r *GroupRepository) GetGroup(ctx context.Context, groupID, userID string) (domain.Group, error) {
	result, err := r.read(ctx, getGroupQuery, map[string]any{"groupId": groupID, "userId": userID})
	if err != nil {
		return domain.Group{}, err
	}
	if len(result.Records) == 0 {
		return domain.Group{}, domain.ErrGroupNotFound
	}
	return toGroup(result.Records[0].AsMap()), nil
}

func (r *GroupRepository) ListMembers(ctx context.Context, groupID string) ([]domain.Member, error) {
	result, err := r.read(ctx, listMembersQuery, map[string]any{"groupId": groupID})
	if err != nil {
		return nil, err
	}
	members := make([]domain.Member, 0, len(result.Records))
	for _, record := range result.Records {
		row := record.AsMap()
		members = append(members, domain.Member{
			User: domain.User{
				ID:        text(row["id"]),
				Email:     text(row["email"]),
				FirstName: text(row["firstName"]),
				LastName:  text(row["lastName"]),
			},
			AddedAt: timestamp(row["addedAt"]),
		})
	}
	return members, nil
}

func (r *GroupRepository) AddMember(ctx context.Context, groupID, ownerID string, member domain.Member) error {
	result, err := r.write(ctx, addMemberQuery, map[string]any{
		"ownerId":   ownerID,
		"groupId":   groupID,
		"memberId":  member.ID,
		"email":     member.Email,
		"firstName": member.FirstName,
		"lastName":  member.LastName,
		"addedAt":   member.AddedAt,
	})
	if err != nil {
		return err
	}
	if len(result.Records) == 0 {
		return domain.ErrGroupNotFound
	}
	if result.Summary.Counters().RelationshipsCreated() == 0 {
		return domain.ErrAlreadyMember
	}
	return nil
}

func (r *GroupRepository) RemoveMember(ctx context.Context, groupID, ownerID, memberID string) error {
	result, err := r.write(ctx, removeMemberQuery, map[string]any{
		"ownerId":  ownerID,
		"groupId":  groupID,
		"memberId": memberID,
	})
	if err != nil {
		return err
	}
	if result.Summary.Counters().RelationshipsDeleted() == 0 {
		return domain.ErrMemberNotFound
	}
	return nil
}

func (r *GroupRepository) read(ctx context.Context, query string, params map[string]any) (*neo4j.EagerResult, error) {
	return r.execute(ctx, query, params, neo4j.ExecuteQueryWithReadersRouting())
}

func (r *GroupRepository) write(ctx context.Context, query string, params map[string]any) (*neo4j.EagerResult, error) {
	return r.execute(ctx, query, params, neo4j.ExecuteQueryWithWritersRouting())
}

func (r *GroupRepository) execute(ctx context.Context, query string, params map[string]any, routing neo4j.ExecuteQueryConfigurationOption) (*neo4j.EagerResult, error) {
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()

	result, err := neo4j.ExecuteQuery(ctx, r.driver, query, params, neo4j.EagerResultTransformer,
		routing, neo4j.ExecuteQueryWithDatabase("neo4j"))
	if err == nil {
		return result, nil
	}
	if neo4j.IsConnectivityError(err) || neo4j.IsTransactionExecutionLimit(err) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return nil, fmt.Errorf("%w: %v", domain.ErrUnavailable, err)
	}
	return nil, err
}

func toGroup(row map[string]any) domain.Group {
	count, _ := row["memberCount"].(int64)
	return domain.Group{
		ID:             text(row["id"]),
		Name:           text(row["name"]),
		OwnerID:        text(row["ownerId"]),
		OwnerEmail:     text(row["ownerEmail"]),
		OwnerFirstName: text(row["ownerFirstName"]),
		OwnerLastName:  text(row["ownerLastName"]),
		MemberCount:    int(count),
		CreatedAt:      timestamp(row["createdAt"]),
	}
}

func text(value any) string {
	s, _ := value.(string)
	return s
}

func timestamp(value any) time.Time {
	t, _ := value.(time.Time)
	return t
}
