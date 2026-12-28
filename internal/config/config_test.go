package config

import (
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		wantErr string // part of the message, or "" when it should work
	}{
		{"defaults", nil, ""},
		{"no database", map[string]string{"DATABASE_URL": ""}, "DATABASE_URL"},
		{"no port", map[string]string{"RESPAWN_ADDR": "localhost"}, "RESPAWN_ADDR"},
		{"public URL with a path", map[string]string{"RESPAWN_PUBLIC_URL": "https://example.com/panel"}, "RESPAWN_PUBLIC_URL"},
		{"odd proxy", map[string]string{"RESPAWN_TRUSTED_PROXIES": "10.0.0.0/8, caddy"}, "caddy"},
		{"ports the wrong way round", map[string]string{"RESPAWN_PORTS": "26000-25000"}, "RESPAWN_PORTS"},
		{"unknown way to sign in", map[string]string{"RESPAWN_AUTH": "ldap"}, "RESPAWN_AUTH"},
		{"SSO without a group", map[string]string{
			"RESPAWN_AUTH": "oidc", "RESPAWN_PUBLIC_URL": "https://respawn.example.com", "RESPAWN_OIDC_ISSUER": "https://auth.example.com/",
			"RESPAWN_OIDC_CLIENT_ID": "respawn", "RESPAWN_OIDC_CLIENT_SECRET": "secret",
		}, "RESPAWN_OIDC_GROUP"},
		{"domain with a port", map[string]string{"RESPAWN_DOMAIN": "play.example.com:25565"}, "RESPAWN_DOMAIN"},
		{"endless session", map[string]string{"RESPAWN_SESSION_DAYS": "0"}, "RESPAWN_SESSION_DAYS"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// make exports the developer's .env: start every case from the same place
			for _, k := range []string{"RESPAWN_ADDR", "RESPAWN_PUBLIC_URL", "RESPAWN_TRUSTED_PROXIES", "RESPAWN_SESSION_DAYS", "RESPAWN_AUTH", "RESPAWN_OIDC_GROUP", "RESPAWN_PORTS", "RESPAWN_DOMAIN", "RESPAWN_JOIN_PORT", "RESPAWN_JOIN_SRV"} {
				t.Setenv(k, "")
			}
			t.Setenv("DATABASE_URL", "postgres://localhost/respawn")
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			_, err := Load()
			if tt.wantErr == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("Load() = %v, want an error about %s", err, tt.wantErr)
			}
		})
	}
}
