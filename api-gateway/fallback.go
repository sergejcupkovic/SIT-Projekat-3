package main

import (
	"context"

	notificationspb "stashr/proto/notifications"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// Notifications are not essential, so the user gets a note instead of an error.
func notificationsFallback(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
	err := invoker(ctx, method, req, reply, cc, opts...)

	code := status.Code(err)
	if code != codes.Unavailable && code != codes.DeadlineExceeded {
		return err
	}
	resp, ok := reply.(*notificationspb.GetNotificationsResponse)
	if !ok {
		return err
	}
	resp.Notifications = []*notificationspb.NotificationItem{{
		Id:        "unavailable",
		Title:     "Notifications are temporarily unavailable",
		Message:   "Your files are not affected. Please check again in a moment.",
		Type:      "warning",
		CreatedAt: timestamppb.Now(),
	}}
	return nil
}
