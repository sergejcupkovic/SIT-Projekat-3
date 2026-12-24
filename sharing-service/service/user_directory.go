package service

import (
	"context"

	"sharing-service/domain"

	userspb "stashr/proto/users"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

type UserDirectory struct {
	client userspb.UserDirectoryServiceClient
}

func NewUserDirectory(conn grpc.ClientConnInterface) *UserDirectory {
	return &UserDirectory{client: userspb.NewUserDirectoryServiceClient(conn)}
}

func (d *UserDirectory) FindByEmail(ctx context.Context, email string) (domain.User, error) {
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		if auth := md.Get("authorization"); len(auth) > 0 {
			ctx = metadata.AppendToOutgoingContext(ctx, "authorization", auth[0])
		}
	}

	resp, err := d.client.FindUserByEmail(ctx, &userspb.FindUserByEmailRequest{Email: email})
	if err != nil {
		return domain.User{}, err
	}
	return domain.User{
		ID:        resp.GetId(),
		Email:     resp.GetEmail(),
		FirstName: resp.GetFirstName(),
		LastName:  resp.GetLastName(),
	}, nil
}
