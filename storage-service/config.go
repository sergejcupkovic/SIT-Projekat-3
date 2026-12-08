package main

import (
	"log"
	"os"
	"time"

	"stashr/proto/resilience"

	"gopkg.in/yaml.v3"
)

type config struct {
	MaxUploadBytes int64             `yaml:"max_upload_bytes"`
	QuotaTimeout   time.Duration     `yaml:"grpc_quota_request_timeout"`
	GRPC           resilience.Config `yaml:",inline"`
}

func loadConfig() config {
	cfg := config{MaxUploadBytes: 200 << 20, QuotaTimeout: 3 * time.Second, GRPC: resilience.DefaultConfig()}

	path := envOr("CONFIG_PATH", "config.yaml")
	b, err := os.ReadFile(path)
	if err != nil {
		log.Fatalf("read config %s: %v", path, err)
	}
	if err := yaml.Unmarshal(b, &cfg); err != nil {
		log.Fatalf("parse config %s: %v", path, err)
	}
	if cfg.MaxUploadBytes <= 0 {
		log.Fatal("max_upload_bytes must be positive")
	}
	if err := cfg.GRPC.Validate(); err != nil {
		log.Fatal(err)
	}
	if cfg.QuotaTimeout <= 0 || cfg.QuotaTimeout >= cfg.GRPC.RequestTimeout {
		log.Fatal("grpc_quota_request_timeout must be positive and below grpc_request_timeout")
	}
	return cfg
}
