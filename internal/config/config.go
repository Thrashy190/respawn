package config

import (
	"fmt"
	"net"
	"os"
)

// Config hold every settings Respawn needs to run.
type Config struct {
	// Addr is where the HTTP servers listens, e.g. "127.0.0.1:8080"
	Addr string
}

// Load reads the environment and fails on a value that cannot be right.
func Load() (Config, error) {
	cfg := Config{Addr: env("RESPAWN_ADDR", "127.0.0.1:8080")}
	if _, _, err := net.SplitHostPort(cfg.Addr); err != nil {
		return Config{}, fmt.Errorf("RESPAWN_ADDR must be like 127.0.0.1:8080: %w", err)
	}
	return cfg, nil
}

// env returns the variable, or fallback when it is unset or empty.
func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
