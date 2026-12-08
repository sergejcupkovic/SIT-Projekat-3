package resilience

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestBreakerOpensAndClosesAgain(t *testing.T) {
	breaker := breakerInterceptor("test", 2, 100*time.Millisecond)
	calls := 0
	answer := status.Error(codes.DeadlineExceeded, "no answer")
	invoker := func(context.Context, string, any, any, *grpc.ClientConn, ...grpc.CallOption) error {
		calls++
		return answer
	}
	call := func() error { return breaker(context.Background(), "test", nil, nil, nil, invoker) }

	_ = call()
	_ = call()
	if err := call(); status.Code(err) != codes.Unavailable || calls != 2 {
		t.Fatalf("an open breaker must not call the service: %d calls, %v", calls, err)
	}

	time.Sleep(150 * time.Millisecond)
	answer = nil
	if err := call(); err != nil {
		t.Fatalf("the service is back, got %v", err)
	}
}
