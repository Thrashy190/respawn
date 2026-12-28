package server

import (
	"context"
	"crypto/subtle"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Thrashy190/respawn/internal/auth"
	"github.com/Thrashy190/respawn/internal/config"
	"github.com/Thrashy190/respawn/internal/store"
)

// Auth signs people in and knows who is behind each request. Every account is an admin.
type Auth struct {
	store Store
	cfg   config.Config

	mu        sync.Mutex
	setupCode string // empty once there is an account, and with SSO

	oidc    *auth.OIDC // nil with local accounts
	flowsMu sync.Mutex
	flows   map[string]pendingFlow

	byUser *auth.Limiter
	byIP   *auth.Limiter
}

// NewAuth prepares signing in. While there are no accounts it prints a code that lets whoever can read the
// server's log create the first one.
func NewAuth(ctx context.Context, st Store, cfg config.Config) (*Auth, error) {
	a := &Auth{
		store:  st,
		cfg:    cfg,
		byUser: auth.NewLimiter(5, 30*time.Second, 15*time.Minute),
		byIP:   auth.NewLimiter(20, 30*time.Second, 15*time.Minute),
	}
	if cfg.Auth == "oidc" {
		a.oidc = auth.NewOIDC(cfg.OIDC, cfg.PublicURL+callbackPath)
		a.flows = map[string]pendingFlow{}
		return a, nil
	}
	n, err := st.CountUsers(ctx)
	if err != nil {
		return nil, err
	}
	if n == 0 {
		a.setupCode = auth.NewSetupCode()
		slog.Info("no accounts yet: open Respawn and create the first one with this setup code", "code", a.setupCode)
	}
	return a, nil
}

func (a *Auth) secure() bool { return strings.HasPrefix(a.cfg.PublicURL, "https://") }

// cookieName uses the __Host- prefix over HTTPS: browsers then refuse the cookie unless it is Secure and belongs to
// this exact host.
func (a *Auth) cookieName() string {
	if a.secure() {
		return "__Host-respawn"
	}
	return "respawn_session"
}

func (a *Auth) setCookie(c *gin.Context, name, value string, life time.Duration) {
	maxAge := int(life.Seconds())
	if value == "" {
		maxAge = -1 // delete it
	}
	http.SetCookie(c.Writer, &http.Cookie{
		Name: name, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: a.secure(), SameSite: http.SameSiteLaxMode,
	})
}

func (a *Auth) startSession(c *gin.Context, user store.User, idToken string) error {
	token, hash := auth.NewToken()
	if err := a.store.CreateSession(c.Request.Context(), hash, user.ID, time.Now().Add(a.cfg.SessionLife), idToken); err != nil {
		return err
	}
	a.setCookie(c, a.cookieName(), token, a.cfg.SessionLife)
	slog.Info("signed in", "username", user.Username, "ip", c.ClientIP())
	return nil
}

// currentUser returns who the request's session belongs to, or nil.
func (a *Auth) currentUser(c *gin.Context) *store.User {
	token, err := c.Cookie(a.cookieName())
	if err != nil || token == "" {
		return nil
	}
	user, err := a.store.SessionUser(c.Request.Context(), auth.HashToken(token))
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			slog.Error("look up a session", "err", err)
		}
		return nil
	}
	// After switching between accounts and SSO, sessions of the other kind stop counting
	if user.SSO != (a.oidc != nil) {
		return nil
	}
	return &user
}

// requireUser stops every request without a session.
func (a *Auth) requireUser(c *gin.Context) {
	user := a.currentUser(c)
	if user == nil {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "sign in first"})
		return
	}
	c.Set("username", user.Username)
}

// session tells the web app which screen to show: setting up, signing in, or the servers.
func (a *Auth) session(c *gin.Context) {
	a.mu.Lock()
	setup := a.setupCode != ""
	a.mu.Unlock()
	res := gin.H{"user": a.currentUser(c), "setup": setup}
	if a.oidc != nil {
		res["sso"] = a.cfg.OIDC.Label
	}
	c.JSON(http.StatusOK, res)
}

type credentials struct {
	Code     string `json:"code"`
	Username string `json:"username"`
	Password string `json:"password"`
}

// usernameRule keeps usernames to what is easy to type and to read in a log.
var usernameRule = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{1,31}$`)

// CleanUsername returns the username as it is stored, or says what is wrong with it.
func CleanUsername(name string) (string, error) {
	name = strings.ToLower(strings.TrimSpace(name))
	if !usernameRule.MatchString(name) {
		return "", errors.New("use 2 to 32 letters, numbers, dots or dashes in the username")
	}
	return name, nil
}

// setup creates the first account.
func (a *Auth) setup(c *gin.Context) {
	var req credentials
	if !bind(c, &req) || a.limited(c, "") {
		return
	}
	// Held until the end, so that two people with the code cannot both use it
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.setupCode == "" {
		c.JSON(http.StatusConflict, gin.H{"error": "Respawn is already set up"})
		return
	}
	if subtle.ConstantTimeCompare([]byte(auth.NormalizeSetupCode(req.Code)), []byte(a.setupCode)) != 1 {
		a.byIP.Fail(c.ClientIP())
		c.JSON(http.StatusForbidden, gin.H{"error": "that is not the setup code in Respawn's log"})
		return
	}
	username, err := CleanUsername(req.Username)
	if err == nil {
		err = auth.CheckPasswordRules(req.Password, username)
	}
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		fail(c, err)
		return
	}
	user, err := a.store.CreateUser(c.Request.Context(), username, hash)
	if err != nil {
		fail(c, err)
		return
	}
	a.setupCode = ""
	if err := a.startSession(c, user, ""); err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, user)
}

func (a *Auth) login(c *gin.Context) {
	var req credentials
	if !bind(c, &req) {
		return
	}
	if a.oidc != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "Respawn signs people in with SSO"})
		return
	}
	username := strings.ToLower(strings.TrimSpace(req.Username))
	if a.limited(c, username) {
		return
	}
	user, hash, err := a.store.Credentials(c.Request.Context(), username)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		fail(c, err)
		return
	}
	// An unknown username takes as long as a known one, so the time does not tell which exist
	ok := false
	if err != nil {
		auth.CheckNoPassword(req.Password)
	} else {
		ok = auth.CheckPassword(hash, req.Password)
	}
	if !ok {
		a.byUser.Fail(username)
		a.byIP.Fail(c.ClientIP())
		slog.Warn("sign-in failed", "username", username, "ip", c.ClientIP())
		c.JSON(http.StatusUnauthorized, gin.H{"error": "wrong username or password"})
		return
	}
	a.byUser.Succeed(username)
	if err := a.startSession(c, user, ""); err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, user)
}

func (a *Auth) logout(c *gin.Context) {
	var idToken string
	if token, err := c.Cookie(a.cookieName()); err == nil {
		if idToken, err = a.store.DeleteSession(c.Request.Context(), auth.HashToken(token)); err != nil {
			fail(c, err)
			return
		}
	}
	a.setCookie(c, a.cookieName(), "", 0)
	res := gin.H{}
	if a.oidc != nil {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
		defer cancel()
		// Where to end the session at the provider too, when it offers that
		if u := a.oidc.LogoutURL(ctx, idToken, a.cfg.PublicURL+"/"); u != "" {
			res["redirect"] = u
		}
	}
	c.JSON(http.StatusOK, res)
}

// limited refuses the request while its address, or the username it tries, has too many failures behind it.
func (a *Auth) limited(c *gin.Context, username string) bool {
	wait := a.byIP.Wait(c.ClientIP())
	if username != "" {
		wait = max(wait, a.byUser.Wait(username))
	}
	if wait <= 0 {
		return false
	}
	c.Header("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
	c.JSON(http.StatusTooManyRequests, gin.H{"error": "too many attempts: wait " + wait.Round(time.Second).String()})
	return true
}
