package middleware

import (
	"context"
	"fmt"
	"strings"

	sharingpb "stashr/proto/sharing"

	"github.com/golang-jwt/jwt/v5"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type Caller struct {
	ID    string
	Email string
}

type callerKey struct{}

var sharingMethodPrefix = "/" + sharingpb.SharingService_ServiceDesc.ServiceName + "/"

func WithCaller(ctx context.Context, caller Caller) context.Context {
	return context.WithValue(ctx, callerKey{}, caller)
}

func CallerFrom(ctx context.Context) (Caller, bool) {
	caller, ok := ctx.Value(callerKey{}).(Caller)
	return caller, ok
}

func AuthUnaryInterceptor(jwtSecret []byte) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		if !strings.HasPrefix(info.FullMethod, sharingMethodPrefix) {
			return handler(ctx, req)
		}

		caller, err := authenticate(ctx, jwtSecret)
		if err != nil {
			return nil, err
		}
		return handler(WithCaller(ctx, caller), req)
	}
}

func authenticate(ctx context.Context, jwtSecret []byte) (Caller, error) {
	tokenStr, ok := bearerToken(ctx)
	if !ok {
		return Caller{}, status.Error(codes.Unauthenticated, "Missing or invalid Authorization header")
	}

	token, err := jwt.Parse(tokenStr, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return jwtSecret, nil
	}, jwt.WithValidMethods([]string{"HS256"}))
	if err != nil || !token.Valid {
		return Caller{}, status.Error(codes.Unauthenticated, "Invalid or expired session token")
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return Caller{}, status.Error(codes.Unauthenticated, "Invalid token claims")
	}
	if restricted, _ := claims["restricted"].(bool); restricted {
		return Caller{}, status.Error(codes.PermissionDenied, "Restricted token cannot access groups")
	}

	id, _ := claims["sub"].(string)
	email, _ := claims["email"].(string)
	if id == "" || email == "" {
		return Caller{}, status.Error(codes.Unauthenticated, "Invalid user identity in token")
	}
	if role, _ := claims["role"].(string); role != "RK" {
		return Caller{}, status.Error(codes.PermissionDenied, "Access restricted to regular users (RK)")
	}
	return Caller{ID: id, Email: email}, nil
}

func bearerToken(ctx context.Context) (string, bool) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return "", false
	}
	for _, v := range md.Get("authorization") {
		if token, found := strings.CutPrefix(v, "Bearer "); found && token != "" {
			return token, true
		}
	}
	return "", false
}
