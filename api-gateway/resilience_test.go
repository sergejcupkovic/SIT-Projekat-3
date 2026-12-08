package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	notificationspb "stashr/proto/notifications"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestNotificationsFallback(t *testing.T) {
	down := func(context.Context, string, any, any, *grpc.ClientConn, ...grpc.CallOption) error {
		return status.Error(codes.Unavailable, "down")
	}
	resp := &notificationspb.GetNotificationsResponse{}

	err := notificationsFallback(context.Background(), "", nil, resp, nil, down)
	if err != nil || len(resp.Notifications) != 1 {
		t.Fatalf("want the one fallback notification, got %v and %v", resp.Notifications, err)
	}
}

func TestResponseTimeout(t *testing.T) {
	handler := responseTimeout(time.Second, time.Minute, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		if _, ok := r.Context().Deadline(); !ok {
			t.Error("the request has no deadline")
		}
		if r.Header.Get("Grpc-Timeout") != "" {
			t.Error("the client's Grpc-Timeout header was kept")
		}
	}))

	r := httptest.NewRequest(http.MethodGet, "/api/folders", nil)
	r.Header.Set("Grpc-Timeout", "1H")
	handler.ServeHTTP(httptest.NewRecorder(), r)
}
