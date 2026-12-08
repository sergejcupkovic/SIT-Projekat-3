package resilience

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/backoff"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"
)

const MinPingInterval = 10 * time.Second

const maxRetryAttempts = 5

type Config struct {
	RequestTimeout      time.Duration `yaml:"grpc_request_timeout"`
	SlowRequestTimeout  time.Duration `yaml:"grpc_slow_request_timeout"`
	ConnectTimeout      time.Duration `yaml:"grpc_connect_timeout"`
	ReconnectMaxBackoff time.Duration `yaml:"grpc_reconnect_max_backoff"`
	KeepaliveTime       time.Duration `yaml:"grpc_keepalive_time"`
	KeepaliveTimeout    time.Duration `yaml:"grpc_keepalive_timeout"`
	RetryMaxAttempts    int           `yaml:"grpc_retry_max_attempts"`
	RetryInitialBackoff time.Duration `yaml:"grpc_retry_initial_backoff"`
	RetryMaxBackoff     time.Duration `yaml:"grpc_retry_max_backoff"`
	BreakerMaxFailures  int           `yaml:"grpc_breaker_max_failures"`
	BreakerOpenTimeout  time.Duration `yaml:"grpc_breaker_open_timeout"`
}

func DefaultConfig() Config {
	return Config{
		RequestTimeout:      10 * time.Second,
		SlowRequestTimeout:  45 * time.Second,
		ConnectTimeout:      5 * time.Second,
		ReconnectMaxBackoff: 5 * time.Second,
		KeepaliveTime:       30 * time.Second,
		KeepaliveTimeout:    10 * time.Second,
		RetryMaxAttempts:    3,
		RetryInitialBackoff: 100 * time.Millisecond,
		RetryMaxBackoff:     1 * time.Second,
		BreakerMaxFailures:  5,
		BreakerOpenTimeout:  10 * time.Second,
	}
}

func (c Config) Validate() error {
	switch {
	case c.RequestTimeout <= 0 || c.SlowRequestTimeout <= 0:
		return fmt.Errorf("grpc_request_timeout and grpc_slow_request_timeout must be positive")
	case c.ConnectTimeout <= 0 || c.ReconnectMaxBackoff <= 0:
		return fmt.Errorf("grpc_connect_timeout and grpc_reconnect_max_backoff must be positive")
	case c.KeepaliveTime < MinPingInterval:
		return fmt.Errorf("grpc_keepalive_time must be at least %s (the servers reject more frequent pings)", MinPingInterval)
	case c.KeepaliveTimeout <= 0:
		return fmt.Errorf("grpc_keepalive_timeout must be positive")
	case c.RetryMaxAttempts < 1 || c.RetryMaxAttempts > maxRetryAttempts:
		return fmt.Errorf("grpc_retry_max_attempts must be 1..%d", maxRetryAttempts)
	case c.RetryInitialBackoff <= 0 || c.RetryMaxBackoff < c.RetryInitialBackoff:
		return fmt.Errorf("grpc_retry_initial_backoff must be positive and not above grpc_retry_max_backoff")
	case c.BreakerMaxFailures < 1 || c.BreakerOpenTimeout <= 0:
		return fmt.Errorf("grpc_breaker_max_failures and grpc_breaker_open_timeout must be positive")
	}
	return nil
}

func NewClient(target string, cfg Config, extra ...grpc.DialOption) (*grpc.ClientConn, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	serviceConfig, err := cfg.serviceConfigJSON()
	if err != nil {
		return nil, err
	}

	opts := []grpc.DialOption{
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithConnectParams(grpc.ConnectParams{
			Backoff: backoff.Config{
				BaseDelay:  500 * time.Millisecond,
				Multiplier: 1.6,
				Jitter:     0.2,
				MaxDelay:   cfg.ReconnectMaxBackoff,
			},
			MinConnectTimeout: cfg.ConnectTimeout,
		}),
		grpc.WithKeepaliveParams(keepalive.ClientParameters{
			Time:                cfg.KeepaliveTime,
			Timeout:             cfg.KeepaliveTimeout,
			PermitWithoutStream: true,
		}),
		grpc.WithDefaultServiceConfig(serviceConfig),
		// The breaker comes first, so a call with all its retries counts once.
		grpc.WithChainUnaryInterceptor(
			breakerInterceptor(target, cfg.BreakerMaxFailures, cfg.BreakerOpenTimeout),
			timeoutInterceptor(cfg.RequestTimeout, cfg.SlowRequestTimeout),
		),
	}
	return grpc.NewClient(target, append(opts, extra...)...)
}

func ServerOptions() []grpc.ServerOption {
	return []grpc.ServerOption{
		grpc.KeepaliveEnforcementPolicy(keepalive.EnforcementPolicy{
			MinTime:             MinPingInterval,
			PermitWithoutStream: true,
		}),
	}
}

func timeoutInterceptor(normal, slow time.Duration) grpc.UnaryClientInterceptor {
	return func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		timeout := normal
		if SlowMethods[method] {
			timeout = slow
		}
		ctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		return invoker(ctx, method, req, reply, cc, opts...)
	}
}

type methodName struct {
	Service string `json:"service"`
	Method  string `json:"method"`
}

type retryPolicy struct {
	MaxAttempts          int      `json:"maxAttempts"`
	InitialBackoff       string   `json:"initialBackoff"`
	MaxBackoff           string   `json:"maxBackoff"`
	BackoffMultiplier    float64  `json:"backoffMultiplier"`
	RetryableStatusCodes []string `json:"retryableStatusCodes"`
}

type methodConfig struct {
	Name        []methodName `json:"name"`
	RetryPolicy *retryPolicy `json:"retryPolicy,omitempty"`
}

type retryThrottling struct {
	MaxTokens  int     `json:"maxTokens"`
	TokenRatio float64 `json:"tokenRatio"`
}

type serviceConfig struct {
	MethodConfig    []methodConfig   `json:"methodConfig,omitempty"`
	RetryThrottling *retryThrottling `json:"retryThrottling,omitempty"`
}

func (c Config) serviceConfigJSON() (string, error) {
	sc := serviceConfig{}
	if c.RetryMaxAttempts > 1 {
		names := make([]methodName, 0, len(RetryableMethods))
		for _, full := range RetryableMethods {
			n, err := splitMethod(full)
			if err != nil {
				return "", err
			}
			names = append(names, n)
		}
		sc.MethodConfig = []methodConfig{{
			Name: names,
			RetryPolicy: &retryPolicy{
				MaxAttempts:          c.RetryMaxAttempts,
				InitialBackoff:       seconds(c.RetryInitialBackoff),
				MaxBackoff:           seconds(c.RetryMaxBackoff),
				BackoffMultiplier:    2,
				RetryableStatusCodes: []string{"UNAVAILABLE"},
			},
		}}
		sc.RetryThrottling = &retryThrottling{MaxTokens: 10, TokenRatio: 0.1}
	}
	b, err := json.Marshal(sc)
	return string(b), err
}

func splitMethod(full string) (methodName, error) {
	parts := strings.Split(strings.TrimPrefix(full, "/"), "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return methodName{}, fmt.Errorf("bad gRPC method name %q", full)
	}
	return methodName{Service: parts[0], Method: parts[1]}, nil
}

func seconds(d time.Duration) string {
	return fmt.Sprintf("%gs", d.Seconds())
}
