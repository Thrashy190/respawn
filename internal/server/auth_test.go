package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Thrashy190/respawn/internal/config"
	"github.com/Thrashy190/respawn/internal/games"
	"github.com/Thrashy190/respawn/internal/store/storetest"
)

// client is a browser with cookies, talking to a running Respawn.
type client struct {
	*http.Client
	t    *testing.T
	base string
}

func (c client) do(method, path string, body any) (int, map[string]any) {
	c.t.Helper()
	b, _ := json.Marshal(body)
	req, err := http.NewRequest(method, c.base+path, bytes.NewReader(b))
	if err != nil {
		c.t.Fatal(err)
	}
	res, err := c.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func newBrowser(t *testing.T, base string) client {
	jar, _ := cookiejar.New(nil)
	return client{&http.Client{Jar: jar}, t, base}
}

func start(t *testing.T) (*Auth, client) {
	st := storetest.Open(t)
	a, err := NewAuth(context.Background(), st, config.Config{SessionLife: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(NewRouter(st, a, games.NewManager(st, nil, games.NewCatalog(), games.Config{}), fstest.MapFS{"index.html": {Data: []byte("the app")}}))
	t.Cleanup(srv.Close)
	return a, newBrowser(t, srv.URL)
}

const goodPassword = "a long enough one"

func TestSetupAndSignIn(t *testing.T) {
	a, me := start(t)
	code := a.setupCode

	if status, _ := me.do("GET", "/api/servers", nil); status != 401 {
		t.Errorf("without a session: %d, want 401", status)
	}
	if status, _ := me.do("POST", "/api/setup", credentials{"AAAA-AAAA-AAAA", "ada", goodPassword}); status != 403 {
		t.Errorf("wrong setup code: %d, want 403", status)
	}
	if status, _ := me.do("POST", "/api/setup", credentials{code, "ada", "short"}); status != 400 {
		t.Errorf("short password: %d, want 400", status)
	}
	if status, _ := me.do("POST", "/api/setup", credentials{code, "ada", goodPassword}); status != 201 {
		t.Fatalf("setup: %d, want 201", status)
	}
	if status, _ := me.do("GET", "/api/servers", nil); status != 200 {
		t.Errorf("after setting up: %d, want 200", status)
	}
	other := newBrowser(t, me.base)
	if status, _ := other.do("POST", "/api/setup", credentials{code, "eve", goodPassword}); status != 409 {
		t.Errorf("setting up twice: %d, want 409", status)
	}

	if status, _ := me.do("POST", "/api/logout", nil); status != 200 {
		t.Errorf("logout: %d", status)
	}
	if status, _ := me.do("GET", "/api/servers", nil); status != 401 {
		t.Errorf("after signing out: %d, want 401", status)
	}
	if status, _ := me.do("POST", "/api/login", credentials{Username: " ADA ", Password: goodPassword}); status != 200 {
		t.Errorf("login: %d, want 200", status)
	}
	if status, _ := me.do("GET", "/api/servers", nil); status != 200 {
		t.Errorf("after signing in: %d, want 200", status)
	}
}

func TestGuessingIsSlowedDown(t *testing.T) {
	_, eve := start(t)
	for i := range 6 {
		if status, _ := eve.do("POST", "/api/login", credentials{Username: "ada", Password: "guess"}); status != 401 {
			t.Fatalf("guess %d: %d, want 401", i, status)
		}
	}
	if status, _ := eve.do("POST", "/api/login", credentials{Username: "ada", Password: "guess"}); status != 429 {
		t.Errorf("guess after the limit: %d, want 429", status)
	}
}

func TestOtherSitesAreRefused(t *testing.T) {
	_, me := start(t)
	req, _ := http.NewRequest("POST", me.base+"/api/logout", nil)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	res, err := me.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 403 {
		t.Errorf("a cross-site POST gave %d, want 403", res.StatusCode)
	}
}
