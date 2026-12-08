package main

import (
	"log"
	"os"
	"time"

	"stashr/proto/resilience"

	"gopkg.in/yaml.v3"
)

// writeTimeout is when the server cuts the connection, so response timeouts stay below it.
const writeTimeout = 60 * time.Second

type config struct {
	MaxUploadBytes     int64             `yaml:"max_upload_bytes"`
	RateLimitPerSecond float64           `yaml:"rate_limit_per_second"`
	RateLimitBurst     int               `yaml:"rate_limit_burst"`
	ResponseTimeout    time.Duration     `yaml:"response_timeout"`
	GRPC               resilience.Config `yaml:",inline"`
}

func loadConfig() config {
	cfg := config{MaxUploadBytes: 200 << 20, RateLimitPerSecond: 1, RateLimitBurst: 20, ResponseTimeout: 15 * time.Second, GRPC: resilience.DefaultConfig()}

	path := env("CONFIG_PATH", "config.yaml")
	b, err := os.ReadFile(path)
	if err != nil {
		log.Fatalf("read config %s: %v", path, err)
	}
	if err := yaml.Unmarshal(b, &cfg); err != nil {
		log.Fatalf("parse config %s: %v", path, err)
	}
	if cfg.MaxUploadBytes <= 0 || cfg.RateLimitPerSecond <= 0 || cfg.RateLimitBurst < 1 {
		log.Fatal("max_upload_bytes, rate_limit_per_second and rate_limit_burst must be positive")
	}
	if err := cfg.GRPC.Validate(); err != nil {
		log.Fatal(err)
	}
	if cfg.ResponseTimeout < cfg.GRPC.RequestTimeout || cfg.ResponseTimeout >= writeTimeout || cfg.GRPC.SlowRequestTimeout >= writeTimeout {
		log.Fatalf("response_timeout must be at least grpc_request_timeout, and it and grpc_slow_request_timeout below %s", writeTimeout)
	}
	return cfg
}
