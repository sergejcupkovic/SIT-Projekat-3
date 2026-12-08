package resilience

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/sony/gobreaker/v2"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/status"
)

const (
	unavailableMessage = "The service is temporarily unavailable, please try again shortly."
	timeoutMessage     = "The service did not answer in time, please try again."
)

// One breaker per connection: a service that keeps not answering is not called for a while.
func breakerInterceptor(target string, maxFailures int, openTimeout time.Duration) grpc.UnaryClientInterceptor {
	breaker := gobreaker.NewCircuitBreaker[any](gobreaker.Settings{
		Name:    target,
		Timeout: openTimeout,
		ReadyToTrip: func(c gobreaker.Counts) bool {
			return c.ConsecutiveFailures >= uint32(maxFailures)
		},
		// A call the user gave up on says nothing about the service.
		IsExcluded: func(err error) bool { return status.Code(err) == codes.Canceled },
		OnStateChange: func(name string, from, to gobreaker.State) {
			log.Printf("circuit breaker %s: %s -> %s", name, from, to)
		},
	})

	return func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		var callErr error
		_, err := breaker.Execute(func() (any, error) {
			callErr = invoker(ctx, method, req, reply, cc, opts...)
			return nil, breakerError(cc, method, callErr)
		})
		if errors.Is(err, gobreaker.ErrOpenState) || errors.Is(err, gobreaker.ErrTooManyRequests) {
			return status.Error(codes.Unavailable, unavailableMessage)
		}
		if err != nil {
			return err
		}
		// Drops the "max retries exhausted" text gRPC puts in front of the service's message.
		if inner := errors.Unwrap(callErr); inner != nil {
			return inner
		}
		return callErr
	}
}

// nil means the service answered, even if the answer is an error.
func breakerError(cc *grpc.ClientConn, method string, err error) error {
	switch status.Code(err) {
	case codes.Canceled:
		return err
	case codes.DeadlineExceeded:
		log.Printf("%s: %v", method, err)
		return status.Error(codes.DeadlineExceeded, timeoutMessage)
	case codes.Unavailable:
		// On a working connection the service sent this itself, e.g. "users-service is down".
		if cc.GetState() != connectivity.Ready {
			log.Printf("%s: %v", method, err)
			return status.Error(codes.Unavailable, unavailableMessage)
		}
	}
	return nil
}
