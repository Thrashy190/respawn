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
	// Auth is "local" (accounts kept by Respawn) or "oidc" (single sign-on).
	Auth string
	OIDC OIDC

	// GameBind is the address of this machine where the game servers answer.
	GameBind netip.Addr
	// FirstPort and LastPort are the ports they may use.
	FirstPort, LastPort int
	// MaxMemoryMB is the most memory one of them may ask for.
	MaxMemoryMB int

	// DataDir is where the backups are kept.
	DataDir string
	// BackupEvery is how often a running server is backed up by itself; 0 is never.
	BackupEvery time.Duration
	// BackupKeep is how many of those are kept for each server.
	BackupKeep int
}

// OIDC is the OpenID Connect provider people sign in with when Auth is "oidc".
type OIDC struct {
	// Issuer is kept exactly as given: the provider must name the same one, trailing slash included.
	Issuer       string
	ClientID     string
	ClientSecret string
	// Scopes are asked for besides openid.
	Scopes []string
	// GroupsClaim names the claim that lists a person's groups.
	GroupsClaim string
	// Group is the group a person must be in. It is required: everyone who gets in is an admin.
	Group string
	// Label names the provider on the sign-in button.
	Label string
}

// Load reads the environment. It reports every wrong value at once, so a mistake shows at start and not at the
// first sign-in.
func Load() (Config, error) {
	cfg := Config{
		Addr:           env("RESPAWN_ADDR", "127.0.0.1:8080"),
		DatabaseURL:    env("DATABASE_URL", ""),
		PublicURL:      strings.TrimRight(env("RESPAWN_PUBLIC_URL", ""), "/"),
		TrustedProxies: list(env("RESPAWN_TRUSTED_PROXIES", "")),
		Auth:           strings.ToLower(env("RESPAWN_AUTH", "local")),
		OIDC: OIDC{
			Issuer:       env("RESPAWN_OIDC_ISSUER", ""),
			ClientID:     env("RESPAWN_OIDC_CLIENT_ID", ""),
			ClientSecret: env("RESPAWN_OIDC_CLIENT_SECRET", ""),
			Scopes:       list(env("RESPAWN_OIDC_SCOPES", "profile email")),
			GroupsClaim:  env("RESPAWN_OIDC_GROUPS_CLAIM", "groups"),
			Group:        env("RESPAWN_OIDC_GROUP", ""),
			Label:        env("RESPAWN_OIDC_LABEL", "SSO"),
		},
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
	if cfg.GameBind, err = netip.ParseAddr(env("RESPAWN_GAME_BIND", "127.0.0.1")); err != nil {
		errs = append(errs, fmt.Errorf("RESPAWN_GAME_BIND: %w", err))
	}
	ports := env("RESPAWN_PORTS", "25565-25574")
	first, last, _ := strings.Cut(ports, "-")
	var errFirst, errLast error
	cfg.FirstPort, errFirst = strconv.Atoi(first)
	cfg.LastPort, errLast = strconv.Atoi(last)
	if errFirst != nil || errLast != nil || cfg.FirstPort < 1024 || cfg.LastPort > 65535 || cfg.FirstPort > cfg.LastPort {
		errs = append(errs, fmt.Errorf("RESPAWN_PORTS must be a range like 25565-25574, from 1024 up: got %q", ports))
	}
	if cfg.MaxMemoryMB, err = strconv.Atoi(env("RESPAWN_MAX_MEMORY_MB", "8192")); err != nil || cfg.MaxMemoryMB < 1024 {
		errs = append(errs, errors.New("RESPAWN_MAX_MEMORY_MB must be a number of megabytes, 1024 or more"))
	}
	cfg.DataDir = env("RESPAWN_DATA_DIR", "data")
	hours, err := strconv.Atoi(env("RESPAWN_BACKUP_HOURS", "24"))
	if err != nil || hours < 0 {
		errs = append(errs, errors.New("RESPAWN_BACKUP_HOURS must be a number of hours, or 0 for no automatic backups"))
	}
	cfg.BackupEvery = time.Duration(hours) * time.Hour
	if cfg.BackupKeep, err = strconv.Atoi(env("RESPAWN_BACKUP_KEEP", "7")); err != nil || cfg.BackupKeep < 1 {
		errs = append(errs, errors.New("RESPAWN_BACKUP_KEEP must be 1 or more"))
	}
	switch cfg.Auth {
	case "local":
	case "oidc":
		for name, value := range map[string]string{
			"RESPAWN_PUBLIC_URL": cfg.PublicURL, "RESPAWN_OIDC_ISSUER": cfg.OIDC.Issuer, "RESPAWN_OIDC_CLIENT_ID": cfg.OIDC.ClientID,
			"RESPAWN_OIDC_CLIENT_SECRET": cfg.OIDC.ClientSecret, "RESPAWN_OIDC_GROUP": cfg.OIDC.Group,
		} {
			if value == "" {
				errs = append(errs, fmt.Errorf("RESPAWN_AUTH=oidc needs %s", name))
			}
		}
	default:
		errs = append(errs, fmt.Errorf("RESPAWN_AUTH must be local or oidc: got %q", cfg.Auth))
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
