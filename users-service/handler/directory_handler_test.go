package handler

import (
	"context"
	"testing"
	"time"

	"users-service/config"
	"users-service/domain"
	"users-service/service"

	userspb "stashr/proto/users"

	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type fakeUsers map[string]*domain.User

func (f fakeUsers) FindByEmail(_ context.Context, email string) (*domain.User, error) {
	if u, ok := f[email]; ok {
		return u, nil
	}
	return nil, mongo.ErrNoDocuments
}

func TestFindUserByEmail(t *testing.T) {
	oldSecret, oldCfg := service.JWTSecret, service.Cfg
	t.Cleanup(func() { service.JWTSecret, service.Cfg = oldSecret, oldCfg })
	service.JWTSecret = []byte("test-secret-test-secret-test-secret-test")
	service.Cfg = &config.Config{JWTTTL: time.Hour}

	ana := &domain.User{ID: primitive.NewObjectID(), Email: "ana@example.com", FirstName: "Ana", Role: domain.RoleRegular, IsVerified: true}
	h := NewDirectoryHandler(fakeUsers{
		"ana@example.com":   ana,
		"new@example.com":   {Email: "new@example.com", Role: domain.RoleRegular},
		"admin@example.com": {Email: "admin@example.com", Role: domain.RoleAdmin, IsVerified: true},
	})

	token, err := service.GenerateJWTToken(primitive.NewObjectID().Hex(), "me@example.com", "RK")
	if err != nil {
		t.Fatal(err)
	}
	signedIn := metadata.NewIncomingContext(context.Background(), metadata.Pairs("authorization", "Bearer "+token))

	tests := []struct {
		name  string
		ctx   context.Context
		email string
		want  codes.Code
	}{
		{"verified regular user", signedIn, "  Ana@Example.com ", codes.OK},
		{"no token", context.Background(), "ana@example.com", codes.Unauthenticated},
		{"malformed email", signedIn, "ana", codes.InvalidArgument},
		{"unknown", signedIn, "nobody@example.com", codes.NotFound},
		{"not verified", signedIn, "new@example.com", codes.NotFound},
		{"administrator", signedIn, "admin@example.com", codes.NotFound},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := h.FindUserByEmail(tc.ctx, &userspb.FindUserByEmailRequest{Email: tc.email})
			if status.Code(err) != tc.want {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
			if tc.want == codes.OK && got.GetId() != ana.ID.Hex() {
				t.Errorf("got user %q, want %q", got.GetId(), ana.ID.Hex())
			}
		})
	}
}
