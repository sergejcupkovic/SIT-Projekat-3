package domain

import (
	"errors"
	"time"
)

var (
	ErrGroupNotFound  = errors.New("group not found")
	ErrNotOwner       = errors.New("caller is not the group owner")
	ErrAlreadyMember  = errors.New("user is already a member")
	ErrMemberNotFound = errors.New("user is not a member")
	ErrUnavailable    = errors.New("graph database is unavailable")
)

type User struct {
	ID        string
	Email     string
	FirstName string
	LastName  string
}

type Group struct {
	ID             string
	Name           string
	OwnerID        string
	OwnerEmail     string
	OwnerFirstName string
	OwnerLastName  string
	MemberCount    int
	CreatedAt      time.Time
}

type Member struct {
	User
	AddedAt time.Time
}
