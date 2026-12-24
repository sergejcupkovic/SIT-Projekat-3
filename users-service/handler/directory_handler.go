package handler

import (
	"context"
	"errors"
	"log"

	"users-service/domain"
	"users-service/service"

	userspb "stashr/proto/users"

	"go.mongodb.org/mongo-driver/mongo"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type userFinder interface {
	FindByEmail(ctx context.Context, email string) (*domain.User, error)
}

type DirectoryHandler struct {
	userspb.UnimplementedUserDirectoryServiceServer

	users userFinder
}

var _ userspb.UserDirectoryServiceServer = (*DirectoryHandler)(nil)

func NewDirectoryHandler(users userFinder) *DirectoryHandler {
	return &DirectoryHandler{users: users}
}

func (h *DirectoryHandler) FindUserByEmail(ctx context.Context, req *userspb.FindUserByEmailRequest) (*userspb.DirectoryUser, error) {
	if _, err := callerID(ctx); err != nil {
		return nil, err
	}

	email := service.NormalizeEmail(req.GetEmail())
	if err := service.ValidateEmail(email); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	user, err := h.users.FindByEmail(ctx, email)
	if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		log.Printf("find user by email: %v", err)
		return nil, status.Error(codes.Internal, "Error loading user")
	}
	if err != nil || !user.IsVerified || user.Role != domain.RoleRegular {
		return nil, status.Error(codes.NotFound, "User not found")
	}

	return &userspb.DirectoryUser{
		Id:        user.ID.Hex(),
		Email:     user.Email,
		FirstName: user.FirstName,
		LastName:  user.LastName,
	}, nil
}
