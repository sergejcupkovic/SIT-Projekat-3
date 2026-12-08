package main

import (
	"log"
	"os"

	"stashr/proto/resilience"

	"gopkg.in/yaml.v3"
)

type config struct {
	MaxUploadBytes int64             `yaml:"max_upload_bytes"`
	GRPC           resilience.Config `yaml:",inline"`
}

func loadConfig() config {
	cfg := config{MaxUploadBytes: 200 << 20, GRPC: resilience.DefaultConfig()}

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
	return cfg
}
