package server

import (
	"io/fs"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// serveWeb answers everything that is not the API with the web app's files. The app's own screens are after the # of
// the address, which never reaches the server.
func serveWeb(web fs.FS) gin.HandlerFunc {
	files := http.FileServerFS(web)
	return func(c *gin.Context) {
		path := c.Request.URL.Path
		if strings.HasPrefix(path, "/api/") || c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}
		if _, err := fs.Stat(web, "index.html"); err != nil {
			c.String(http.StatusServiceUnavailable, "The web app is not built. Run: make web")
			return
		}
		// Files in /assets have their content's hash in the name, so they never change
		if strings.HasPrefix(path, "/assets/") {
			c.Header("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			c.Header("Cache-Control", "no-cache")
		}
		c.Status(http.StatusOK) // Gin starts from 404 here
		files.ServeHTTP(c.Writer, c.Request)
	}
}
