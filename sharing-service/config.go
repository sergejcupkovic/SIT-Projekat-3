package main

import (
	"log"
	"os"
	"time"

	"stashr/proto/resilience"

	"gopkg.in/yaml.v3"
)

type config struct {
	UserLookupTimeout time.Duration     `yaml:"grpc_user_lookup_timeout"`
	GRPC              resilience.Config `yaml:",inline"`
}

func loadConfig() config {
	cfg := config{UserLookupTimeout: 3 * time.Second, GRPC: resilience.DefaultConfig()}

	path := envOr("CONFIG_PATH", "config.yaml")
	b, err := os.ReadFile(path)
	if err != nil {
		log.Fatalf("read config %s: %v", path, err)
	}
	if err := yaml.Unmarshal(b, &cfg); err != nil {
		log.Fatalf("parse config %s: %v", path, err)
	}
	if err := cfg.GRPC.Validate(); err != nil {
		log.Fatal(err)
	}
	if cfg.UserLookupTimeout <= 0 || cfg.UserLookupTimeout >= cfg.GRPC.RequestTimeout {
		log.Fatal("grpc_user_lookup_timeout must be positive and below grpc_request_timeout")
	}
	return cfg
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
