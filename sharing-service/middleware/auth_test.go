package middleware

import (
	"context"
	"testing"
	"time"

	sharingpb "stashr/proto/sharing"

	"github.com/golang-jwt/jwt/v5"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

var secret = []byte("test-secret-test-secret-test-secret-test")

func signToken(t *testing.T, key []byte, change jwt.MapClaims) string {
	t.Helper()
	claims := jwt.MapClaims{"sub": "u1", "email": "u1@example.com", "role": "RK", "exp": time.Now().Add(time.Hour).Unix()}
	for k, v := range change {
		claims[k] = v
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return "Bearer " + signed
}

func TestAuthInterceptor(t *testing.T) {
	tests := []struct {
		name   string
		header string
		want   codes.Code
	}{
		{"no token", "", codes.Unauthenticated},
		{"forged token", signToken(t, []byte("some-other-secret-some-other-secret"), nil), codes.Unauthenticated},
		{"expired token", signToken(t, secret, jwt.MapClaims{"exp": time.Now().Add(-time.Hour).Unix()}), codes.Unauthenticated},
		{"restricted token", signToken(t, secret, jwt.MapClaims{"restricted": true}), codes.PermissionDenied},
		{"administrator", signToken(t, secret, jwt.MapClaims{"role": "A"}), codes.PermissionDenied},
		{"regular user", signToken(t, secret, nil), codes.OK},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("authorization", tc.header))
			info := &grpc.UnaryServerInfo{FullMethod: sharingpb.SharingService_CreateGroup_FullMethodName}
			var caller Caller
			next := func(ctx context.Context, _ any) (any, error) {
				caller, _ = CallerFrom(ctx)
				return nil, nil
			}

			_, err := AuthUnaryInterceptor(secret)(ctx, nil, info, next)
			if status.Code(err) != tc.want {
				t.Fatalf("got %v, want %v", status.Code(err), tc.want)
			}
			if tc.want == codes.OK && caller != (Caller{ID: "u1", Email: "u1@example.com"}) {
				t.Errorf("unexpected caller %+v", caller)
			}
		})
	}
}
