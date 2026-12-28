// Package server is Respawn's HTTP server.
package server

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Thrashy190/respawn/internal/games"
	"github.com/Thrashy190/respawn/internal/store"
)

// Store is what the handlers need from the database.
type Store interface {
	Ping(ctx context.Context) error

	CountUsers(ctx context.Context) (int, error)
	CreateUser(ctx context.Context, username, passwordHash string) (store.User, error)
	Credentials(ctx context.Context, username string) (store.User, string, error)
	SSOUser(ctx context.Context, issuer, subject, username string) (store.User, error)
	CreateSession(ctx context.Context, tokenHash []byte, userID string, expires time.Time, idToken string) error
	SessionUser(ctx context.Context, tokenHash []byte) (store.User, error)
	DeleteSession(ctx context.Context, tokenHash []byte) (idToken string, err error)
}

type handlers struct {
	store Store
	games *games.Manager
}

// maxBody caps what a request may send.
const maxBody = 1 << 20

// NewRouter builds the handler that answers every request. Everything but the health check and signing in needs a
// session.
func NewRouter(st Store, a *Auth, g *games.Manager, web fs.FS) http.Handler {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	// Gin believes every X-Forwarded-For by default; only the proxies in the settings are believed here
	if err := r.SetTrustedProxies(a.cfg.TrustedProxies); err != nil {
		panic(err) // config.Load already checked them
	}
	r.Use(logRequests(), gin.Recovery(), secureHeaders)

	h := &handlers{store: st, games: g}
	open := r.Group("/api", limitBody)
	open.GET("/health", h.health)
	open.GET("/session", a.session)
	open.POST("/setup", a.setup)
	open.POST("/login", a.login)
	open.POST("/logout", a.logout)
	// From the router, for players who have no account here. It asks for no secret because it does nothing that
	// anyone could not already do through the router: say an address and a player's name.
	open.POST("/wake", h.wake)

	r.GET("/auth/oidc/login", a.ssoLogin)
	r.GET("/auth/oidc/callback", a.ssoCallback)

	api := open.Group("", a.requireUser)
	api.GET("/games", h.listGames)
	api.GET("/versions", h.versions)
	api.GET("/dashboard", h.dashboard)
	api.GET("/servers", h.listServers)
	api.POST("/servers", h.createServer)
	one := api.Group("/servers/:id")
	one.GET("", h.server)
	one.PATCH("", h.updateServer)
	one.DELETE("", h.deleteServer)
	one.POST("/start", h.startServer)
	one.POST("/stop", h.stopServer)
	one.GET("/console", h.console)
	one.POST("/console", h.command)
	one.GET("/players", h.listPlayers)
	one.POST("/players", h.addPlayer)
	one.PATCH("/players/:uuid", h.setOp)
	one.DELETE("/players/:uuid", h.removePlayer)
	one.GET("/mods", h.listMods)
	one.GET("/mods/search", h.searchMods)
	one.POST("/mods", h.addMod)
	one.DELETE("/mods/:project", h.removeMod)
	one.GET("/backups", h.listBackups)
	one.POST("/backups", h.createBackup)
	one.GET("/backups/:backup/file", h.backupFile)
	one.POST("/backups/:backup/restore", h.restoreBackup)
	one.DELETE("/backups/:backup", h.deleteBackup)

	r.NoRoute(serveWeb(web))

	// Refuses changes that another website makes a signed-in browser send (CSRF)
	return http.NewCrossOriginProtection().Handler(r)
}

func (h *handlers) health(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()
	if err := h.store.Ping(ctx); err != nil {
		slog.Error("health check", "err", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"status": "database unavailable"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

// bind reads the request's JSON into v, or answers 400.
func bind(c *gin.Context, v any) bool {
	if err := c.ShouldBindJSON(v); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return false
	}
	return true
}

// fail answers with the status that matches err. An unexpected error goes to the log, not to the browser.
func fail(c *gin.Context, err error) {
	status := http.StatusInternalServerError
	var wrong *games.InvalidError
	switch {
	case errors.As(err, &wrong):
		status = http.StatusBadRequest
	case errors.Is(err, games.ErrBusy), errors.Is(err, games.ErrNotRunning), errors.Is(err, store.ErrNoPorts):
		status = http.StatusConflict
	case errors.Is(err, store.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, store.ErrConflict):
		status = http.StatusConflict
	case errors.Is(err, store.ErrInvalid):
		status = http.StatusBadRequest
	}
	if status == http.StatusInternalServerError {
		slog.Error("request failed", "path", c.Request.URL.Path, "err", err)
		c.JSON(status, gin.H{"error": "something went wrong on the server"})
		return
	}
	c.JSON(status, gin.H{"error": err.Error()})
}

func limitBody(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBody)
	c.Header("Cache-Control", "no-store")
}

// secureHeaders keeps the panel out of other sites' frames and scripts from other sites out of the panel.
func secureHeaders(c *gin.Context) {
	h := c.Writer.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "same-origin")
	h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' https://cdn.modrinth.com data:; frame-ancestors 'none'; form-action 'self'; base-uri 'none'; object-src 'none'")
}

func logRequests() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		if c.Request.URL.Path == "/api/health" && c.Writer.Status() == http.StatusOK {
			return // Docker asks every ten seconds
		}
		slog.Info("request",
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"ip", c.ClientIP(),
			"duration", time.Since(start).Round(time.Microsecond))
	}
}
