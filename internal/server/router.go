// Package server is Respawn's HTTP server
package server

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// NewRouter builds the handler that answers every request.
func NewRouter() http.Handler {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	// Gin believes every X-Forwarded-For by default; nil believes none.
	if err := r.SetTrustedProxies(nil); err != nil {
		panic(err)
	}
	r.Use(logRequests(), gin.Recovery())

	api := r.Group("/api")
	api.GET("/health", health)
	return r
}

func health(c *gin.Context) {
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
