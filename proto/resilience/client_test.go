package resilience

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"time"

	userspb "stashr/proto/users"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

type fakeQuota struct {
	userspb.UnimplementedQuotaServiceServer
	failures int32
	delay    time.Duration
	calls    atomic.Int32
}

func (f *fakeQuota) answer(ctx context.Context) (*userspb.QuotaResponse, error) {
	n := f.calls.Add(1)
	if n <= f.failures {
		return nil, status.Error(codes.Unavailable, "service restarting")
	}
	select {
	case <-time.After(f.delay):
		return &userspb.QuotaResponse{Allowed: true}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (f *fakeQuota) GetQuota(ctx context.Context, _ *userspb.GetQuotaRequest) (*userspb.QuotaResponse, error) {
	return f.answer(ctx)
}

func (f *fakeQuota) ReserveQuota(ctx context.Context, _ *userspb.ReserveQuotaRequest) (*userspb.QuotaResponse, error) {
	return f.answer(ctx)
}

func testConfig() Config {
	cfg := DefaultConfig()
	cfg.RequestTimeout = 200 * time.Millisecond
	cfg.RetryInitialBackoff = 10 * time.Millisecond
	cfg.RetryMaxBackoff = 20 * time.Millisecond
	return cfg
}

func startServer(t *testing.T, f *fakeQuota, cfg Config) userspb.QuotaServiceClient {
	t.Helper()
	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer(ServerOptions()...)
	userspb.RegisterQuotaServiceServer(srv, f)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	conn, err := NewClient("passthrough:///bufnet", cfg,
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return userspb.NewQuotaServiceClient(conn)
}

func TestReadOnlyCallIsRetriedWhenUnavailable(t *testing.T) {
	f := &fakeQuota{failures: 2}
	client := startServer(t, f, testConfig())

	if _, err := client.GetQuota(context.Background(), &userspb.GetQuotaRequest{}); err != nil {
		t.Fatalf("GetQuota should succeed on the third attempt, got %v", err)
	}
	if got := f.calls.Load(); got != 3 {
		t.Fatalf("server saw %d calls, want 3", got)
	}
}

func TestRetriesStopAtMaxAttempts(t *testing.T) {
	f := &fakeQuota{failures: 10}
	client := startServer(t, f, testConfig())

	_, err := client.GetQuota(context.Background(), &userspb.GetQuotaRequest{})
	if status.Code(err) != codes.Unavailable {
		t.Fatalf("want UNAVAILABLE after the last attempt, got %v", err)
	}
	if msg := status.Convert(err).Message(); msg != "service restarting" {
		t.Fatalf("want only the service's message, got %q", msg)
	}
	if got := f.calls.Load(); got != 3 {
		t.Fatalf("server saw %d calls, want 3 (grpc_retry_max_attempts)", got)
	}
}

func TestWriteCallIsNotRetried(t *testing.T) {
	f := &fakeQuota{failures: 1}
	client := startServer(t, f, testConfig())

	_, err := client.ReserveQuota(context.Background(), &userspb.ReserveQuotaRequest{SizeBytes: 1})
	if status.Code(err) != codes.Unavailable {
		t.Fatalf("want UNAVAILABLE, got %v", err)
	}
	if got := f.calls.Load(); got != 1 {
		t.Fatalf("ReserveQuota reached the server %d times, want 1 (a retry could reserve twice)", got)
	}
}

func TestSlowCallTimesOut(t *testing.T) {
	f := &fakeQuota{delay: 5 * time.Second}
	client := startServer(t, f, testConfig())

	start := time.Now()
	_, err := client.GetQuota(context.Background(), &userspb.GetQuotaRequest{})
	if status.Code(err) != codes.DeadlineExceeded {
		t.Fatalf("want DEADLINE_EXCEEDED, got %v", err)
	}
	if took := time.Since(start); took > time.Second {
		t.Fatalf("call took %s, the 200ms request timeout did not apply", took)
	}
}

func TestTimeoutCapsALongerCallerDeadline(t *testing.T) {
	f := &fakeQuota{delay: 5 * time.Second}
	client := startServer(t, f, testConfig())

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	start := time.Now()
	if _, err := client.GetQuota(ctx, &userspb.GetQuotaRequest{}); status.Code(err) != codes.DeadlineExceeded {
		t.Fatalf("want DEADLINE_EXCEEDED, got %v", err)
	}
	if took := time.Since(start); took > time.Second {
		t.Fatalf("call took %s, the caller's 1 minute deadline was not capped", took)
	}
}

func TestSlowMethodsGetTheLongerTimeout(t *testing.T) {
	var got time.Duration
	invoker := func(ctx context.Context, _ string, _, _ any, _ *grpc.ClientConn, _ ...grpc.CallOption) error {
		d, _ := ctx.Deadline()
		got = time.Until(d)
		return nil
	}
	intercept := timeoutInterceptor(time.Second, time.Minute)

	for method := range SlowMethods {
		_ = intercept(context.Background(), method, nil, nil, nil, invoker)
		if got < 59*time.Second {
			t.Errorf("%s got a %s deadline, want the slow timeout", method, got)
		}
	}
	_ = intercept(context.Background(), userspb.QuotaService_GetQuota_FullMethodName, nil, nil, nil, invoker)
	if got > time.Second {
		t.Errorf("GetQuota got a %s deadline, want the normal timeout", got)
	}
}

func TestValidateRejectsBadConfig(t *testing.T) {
	cases := map[string]func(*Config){
		"zero request timeout": func(c *Config) { c.RequestTimeout = 0 },
		"pings too often":      func(c *Config) { c.KeepaliveTime = time.Second },
		"no attempts":          func(c *Config) { c.RetryMaxAttempts = 0 },
		"too many attempts":    func(c *Config) { c.RetryMaxAttempts = 6 },
		"backoff max < start":  func(c *Config) { c.RetryMaxBackoff = time.Millisecond },
	}
	for name, change := range cases {
		cfg := DefaultConfig()
		change(&cfg)
		if cfg.Validate() == nil {
			t.Errorf("%s: Validate accepted it", name)
		}
	}
	if err := DefaultConfig().Validate(); err != nil {
		t.Errorf("default config rejected: %v", err)
	}
}
