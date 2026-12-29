// Package config reads Respawn's settings from the environment. docs/configuration.md describes each one.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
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

	// Domain is under which every server gets an address of its own, such as play.example.com; empty for none.
	Domain string
	// JoinPort is the port players have to write after it, or 0 when it is Minecraft's usual one.
	JoinPort int
	// JoinSRV says that a DNS record (SRV) tells the games that port.
	JoinSRV bool
	Router

	// DataDir is where the backups are kept.
	DataDir string
	// BackupEvery is how often a running server is backed up by itself; 0 is never.
	BackupEvery time.Duration
	// BackupKeep is how many of those are kept for each server.
	BackupKeep int

	// EventsURL is where to send what happens to the servers, or empty; EventsToken lets Respawn do it.
	EventsURL, EventsToken string
}

// Router is what "respawn router" needs, which runs apart from the panel and without its database.
type Router struct {
	// RouterAddr is where it listens.
	RouterAddr string
	// RoutesFile is where the panel writes which address is whose, and the router reads it.
	RoutesFile string
	// PanelURL is where the router asks the panel to turn a server on.
	PanelURL string
}

// LoadRouter reads only the router's settings.
func LoadRouter() Router {
	return Router{
		RouterAddr: env("RESPAWN_ROUTER_ADDR", "127.0.0.1:25500"),
		RoutesFile: env("RESPAWN_ROUTES_FILE", filepath.Join(env("RESPAWN_DATA_DIR", "data"), "routes.json")),
		PanelURL:   strings.TrimRight(env("RESPAWN_PANEL_URL", "http://127.0.0.1:8080"), "/"),
	}
}

var domainRule = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]*[a-z0-9])?\.)+[a-z0-9]{2,}$`)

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
	cfg.Router = LoadRouter()
	cfg.Domain = strings.ToLower(env("RESPAWN_DOMAIN", ""))
	if cfg.Domain != "" && !domainRule.MatchString(cfg.Domain) {
		errs = append(errs, fmt.Errorf("RESPAWN_DOMAIN must be like play.example.com: got %q", cfg.Domain))
	}
	if cfg.JoinPort, err = strconv.Atoi(env("RESPAWN_JOIN_PORT", "25565")); err != nil || cfg.JoinPort < 1 || cfg.JoinPort > 65535 {
		errs = append(errs, errors.New("RESPAWN_JOIN_PORT must be a port, from 1 to 65535"))
	}
	if cfg.JoinPort == 25565 {
		cfg.JoinPort = 0
	}
	if cfg.JoinSRV, err = strconv.ParseBool(env("RESPAWN_JOIN_SRV", "false")); err != nil {
		errs = append(errs, errors.New("RESPAWN_JOIN_SRV must be true or false"))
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
	cfg.EventsURL, cfg.EventsToken = env("RESPAWN_EVENTS_URL", ""), env("RESPAWN_EVENTS_TOKEN", "")
	if cfg.EventsURL != "" {
		if u, err := url.Parse(cfg.EventsURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			errs = append(errs, errors.New("RESPAWN_EVENTS_URL must be a web address, like https://alerts.example.com/api/v1/events"))
		}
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
