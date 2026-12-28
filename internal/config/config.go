// Package config reads Respawn's settings from the environment. docs/configuration.md describes each one.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds every setting Respawn needs to run.
type Config struct {
	// Addr is where the HTTP server listens, e.g. "127.0.0.1:8080".
	Addr string
	// DatabaseURL is a Postgres connection string.
	DatabaseURL string
	// PublicURL is the address people open, such as https://respawn.example.com. With https, the session cookie is
	// only sent over HTTPS.
	PublicURL string
	// TrustedProxies are the reverse proxies whose X-Forwarded-For is believed (addresses or CIDR ranges).
	TrustedProxies []string
	// SessionLife is how long a sign-in lasts.
	SessionLife time.Duration
}

// Load reads the environment. It reports every wrong value at once, so a mistake shows at start and not at the
// first sign-in.
func Load() (Config, error) {
	cfg := Config{
		Addr:           env("RESPAWN_ADDR", "127.0.0.1:8080"),
		DatabaseURL:    env("DATABASE_URL", ""),
		PublicURL:      strings.TrimRight(env("RESPAWN_PUBLIC_URL", ""), "/"),
		TrustedProxies: list(env("RESPAWN_TRUSTED_PROXIES", "")),
	}

	var errs []error
	if _, _, err := net.SplitHostPort(cfg.Addr); err != nil {
		errs = append(errs, fmt.Errorf("RESPAWN_ADDR must be like 127.0.0.1:8080: %w", err))
	}
	if cfg.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}
	if cfg.PublicURL != "" {
		u, err := url.Parse(cfg.PublicURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" || u.RawQuery != "" {
			errs = append(errs, fmt.Errorf("RESPAWN_PUBLIC_URL must be like https://respawn.example.com, with no path: got %q", cfg.PublicURL))
		}
	}
	for _, p := range cfg.TrustedProxies {
		_, errPrefix := netip.ParsePrefix(p)
		_, errAddr := netip.ParseAddr(p)
		if errPrefix != nil && errAddr != nil {
			errs = append(errs, fmt.Errorf("RESPAWN_TRUSTED_PROXIES: %q is not an address or a CIDR range", p))
		}
	}
	days, err := strconv.Atoi(env("RESPAWN_SESSION_DAYS", "7"))
	if err != nil || days < 1 || days > 365 {
		errs = append(errs, errors.New("RESPAWN_SESSION_DAYS must be a number from 1 to 365"))
	}
	cfg.SessionLife = time.Duration(days) * 24 * time.Hour
	return cfg, errors.Join(errs...)
}

// env returns the variable, or fallback when it is unset or empty.
func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// list splits a value on commas and spaces.
func list(v string) []string {
	return strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' })
}
