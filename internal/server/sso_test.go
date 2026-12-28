package server

import (
	"context"
	"net/http/httptest"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Thrashy190/respawn/internal/auth/authtest"
	"github.com/Thrashy190/respawn/internal/config"
	"github.com/Thrashy190/respawn/internal/games"
	"github.com/Thrashy190/respawn/internal/store/storetest"
)

func startSSO(t *testing.T) (*authtest.IdP, client) {
	st := storetest.Open(t)
	idp := authtest.New(t)
	idp.User.Groups = []string{"respawn-admins"}
	srv := httptest.NewUnstartedServer(nil)
	a, err := NewAuth(context.Background(), st, config.Config{
		SessionLife: time.Hour, Auth: "oidc", PublicURL: "http://" + srv.Listener.Addr().String(),
		OIDC: config.OIDC{Issuer: idp.Issuer, ClientID: authtest.ClientID, ClientSecret: authtest.ClientSecret, GroupsClaim: "groups", Group: "respawn-admins"},
	})
	if err != nil {
		t.Fatal(err)
	}
	srv.Config.Handler = NewRouter(st, a, games.NewManager(st, nil, games.NewCatalog(), games.Config{}), fstest.MapFS{"index.html": {Data: []byte("the app")}})
	srv.Start()
	t.Cleanup(srv.Close)
	return idp, newBrowser(t, srv.URL)
}

// signIn follows the redirects to the provider and back, and returns where the browser ended.
func signIn(t *testing.T, c client) string {
	t.Helper()
	res, err := c.Get(c.base + "/auth/oidc/login")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	return res.Request.URL.RequestURI()
}

func TestSSO(t *testing.T) {
	idp, me := startSSO(t)
	for _, inUserinfo := range []bool{false, true} {
		idp.GroupsInUserinfoOnly = inUserinfo
		if at := signIn(t, me); at != "/" {
			t.Fatalf("signed in to %s, want /", at)
		}
		if status, _ := me.do("GET", "/api/servers", nil); status != 200 {
			t.Errorf("after SSO: %d, want 200", status)
		}
		status, res := me.do("POST", "/api/logout", nil)
		if status != 200 || res["redirect"] == nil {
			t.Errorf("logout = %d %v, want the provider's address", status, res)
		}
	}
	if status, _ := me.do("POST", "/api/login", credentials{Username: "ada", Password: goodPassword}); status != 409 {
		t.Errorf("a password with SSO on: %d, want 409", status)
	}
}

func TestSSOKeepsOthersOut(t *testing.T) {
	tests := []struct {
		name string
		set  func(*authtest.IdP)
		want string
	}{
		{"another group", func(p *authtest.IdP) { p.User.Groups = []string{"players"} }, "/?signin=denied"},
		{"no groups", func(p *authtest.IdP) { p.User.Groups = nil }, "/?signin=denied"},
		{"replayed token", func(p *authtest.IdP) { p.WrongNonce = true }, "/?signin=failed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			idp, me := startSSO(t)
			tt.set(idp)
			if at := signIn(t, me); at != tt.want {
				t.Errorf("ended at %s, want %s", at, tt.want)
			}
			if status, _ := me.do("GET", "/api/servers", nil); status != 401 {
				t.Errorf("servers: %d, want 401", status)
			}
		})
	}
}

func TestSSOCallbackNeedsThisBrowser(t *testing.T) {
	_, me := startSSO(t)
	res, err := me.Get(me.base + callbackPath + "?state=forged&code=x")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if got := res.Request.URL.RequestURI(); got != "/?signin=expired" {
		t.Errorf("ended at %s", got)
	}
}
