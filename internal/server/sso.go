package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Thrashy190/respawn/internal/auth"
)

const (
	callbackPath = "/auth/oidc/callback"
	flowCookie   = "respawn_flow"
	// flowLife is how long someone has to sign in at the provider.
	flowLife = 10 * time.Minute
	maxFlows = 1000
)

// pendingFlow is a sign-in that went to the provider and has not come back. They live in memory: after a restart,
// whoever was signing in starts again.
type pendingFlow struct {
	flow    auth.Flow
	created time.Time
}

// ssoLogin sends the browser to the provider.
func (a *Auth) ssoLogin(c *gin.Context) {
	if a.oidc == nil {
		c.Redirect(http.StatusFound, "/")
		return
	}
	flow := auth.NewFlow()
	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	target, err := a.oidc.AuthURL(ctx, flow)
	if err != nil {
		slog.Error("SSO sign-in", "err", err)
		backWithError(c, "unavailable")
		return
	}
	if !a.remember(flow) {
		slog.Warn("too many SSO sign-ins under way", "ip", c.ClientIP())
		backWithError(c, "unavailable")
		return
	}
	// Ties the sign-in to this browser: a callback link sent to someone else does not sign them in
	a.setCookie(c, flowCookie, flow.State, flowLife)
	c.Header("Cache-Control", "no-store")
	c.Redirect(http.StatusFound, target)
}

// ssoCallback is where the provider sends the browser back, with a code to exchange for who it is.
func (a *Auth) ssoCallback(c *gin.Context) {
	if a.oidc == nil {
		c.Redirect(http.StatusFound, "/")
		return
	}
	cookie, _ := c.Cookie(flowCookie)
	a.setCookie(c, flowCookie, "", 0)
	if e := c.Query("error"); e != "" {
		slog.Warn("the SSO provider refused the sign-in", "error", e, "description", c.Query("error_description"))
		backWithError(c, "denied")
		return
	}
	state := c.Query("state")
	flow, ok := a.recall(state)
	if !ok || cookie != state {
		backWithError(c, "expired")
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 20*time.Second)
	defer cancel()
	id, idToken, err := a.oidc.Exchange(ctx, flow, c.Query("code"))
	if errors.Is(err, auth.ErrNotAllowed) {
		slog.Warn("SSO sign-in outside the admins group", "username", id.Username, "ip", c.ClientIP())
		backWithError(c, "denied")
		return
	}
	if err != nil {
		slog.Error("SSO sign-in", "err", err)
		backWithError(c, "failed")
		return
	}
	name := id.Username
	if name == "" {
		name = id.Subject
	}
	user, err := a.store.SSOUser(ctx, id.Issuer, id.Subject, name)
	if err == nil {
		err = a.startSession(c, user, idToken)
	}
	if err != nil {
		slog.Error("SSO sign-in", "err", err)
		backWithError(c, "failed")
		return
	}
	c.Redirect(http.StatusFound, "/")
}

// remember keeps a flow until it comes back. It says no when too many are waiting.
func (a *Auth) remember(f auth.Flow) bool {
	a.flowsMu.Lock()
	defer a.flowsMu.Unlock()
	for state, p := range a.flows {
		if time.Since(p.created) > flowLife {
			delete(a.flows, state)
		}
	}
	if len(a.flows) >= maxFlows {
		return false
	}
	a.flows[f.State] = pendingFlow{flow: f, created: time.Now()}
	return true
}

// recall returns the flow with that state, once.
func (a *Auth) recall(state string) (auth.Flow, bool) {
	a.flowsMu.Lock()
	defer a.flowsMu.Unlock()
	p, ok := a.flows[state]
	delete(a.flows, state)
	return p.flow, ok && time.Since(p.created) <= flowLife
}

// backWithError opens the sign-in screen, which explains the reason.
func backWithError(c *gin.Context, reason string) {
	c.Redirect(http.StatusFound, "/?signin="+url.QueryEscape(reason))
}
