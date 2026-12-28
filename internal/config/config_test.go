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
		{"endless session", map[string]string{"RESPAWN_SESSION_DAYS": "0"}, "RESPAWN_SESSION_DAYS"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// make exports the developer's .env: start every case from the same place
			for _, k := range []string{"RESPAWN_ADDR", "RESPAWN_PUBLIC_URL", "RESPAWN_TRUSTED_PROXIES", "RESPAWN_SESSION_DAYS"} {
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
