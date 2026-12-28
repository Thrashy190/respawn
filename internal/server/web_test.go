package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestServeWeb(t *testing.T) {
	built := fstest.MapFS{"index.html": {Data: []byte("the app")}, "assets/x-1.js": {Data: []byte("code")}}
	tests := []struct {
		name, method, path string
		web                fstest.MapFS
		code               int
		body, cache        string
	}{
		{"the app", "GET", "/", built, 200, "the app", "no-cache"},
		{"a file with a hash in its name", "GET", "/assets/x-1.js", built, 200, "code", "public, max-age=31536000, immutable"},
		{"an unknown API path is not the app", "GET", "/api/nope", built, 404, `{"error":"not found"}`, ""},
		{"a post", "POST", "/", built, 404, `{"error":"not found"}`, ""},
		{"without building it", "GET", "/", fstest.MapFS{}, 503, "make web", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			NewRouter(fakeStore{}, &Auth{}, nil, tt.web).ServeHTTP(rec, httptest.NewRequest(tt.method, tt.path, http.NoBody))
			if rec.Code != tt.code || !strings.Contains(rec.Body.String(), tt.body) {
				t.Errorf("got %d %q", rec.Code, rec.Body)
			}
			if tt.cache != "" && rec.Header().Get("Cache-Control") != tt.cache {
				t.Errorf("Cache-Control = %q", rec.Header().Get("Cache-Control"))
			}
		})
	}
}
