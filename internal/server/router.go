// Package server is Respawn's HTTP server.
package server

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// Store is what the handlers need from the database.
type Store interface {
	Ping(ctx context.Context) error
}

type handlers struct {
	store Store
}

// NewRouter builds the handler that answers every request.
func NewRouter(st Store) http.Handler {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	// Gin believes every X-Forwarded-For by default; nil believes none.
	if err := r.SetTrustedProxies(nil); err != nil {
		panic(err)
	}
	r.Use(logRequests(), gin.Recovery())

	h := &handlers{store: st}
	api := r.Group("/api")
	api.GET("/health", h.health)
	return r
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

func logRequests() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		slog.Info("request",
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"duration", time.Since(start))
	}
}
