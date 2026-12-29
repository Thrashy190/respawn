package server

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Thrashy190/respawn/internal/store"
)

func (h *handlers) listGames(c *gin.Context) { c.JSON(http.StatusOK, h.games.Games()) }

func (h *handlers) versions(c *gin.Context) {
	versions, err := h.games.Versions(c.Request.Context(), c.Query("software"))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, versions)
}

func (h *handlers) dashboard(c *gin.Context) {
	d, err := h.games.Dashboard(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, d)
}

func (h *handlers) listServers(c *gin.Context) {
	list, err := h.games.List(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, list)
}

func (h *handlers) createServer(c *gin.Context) {
	var req struct {
		Name       string            `json:"name"`
		Software   string            `json:"software"`
		Version    string            `json:"version"`
		MemoryMB   int               `json:"memoryMb"`
		MaxPlayers int               `json:"maxPlayers"`
		Options    map[string]string `json:"options"`
		Accepted   bool              `json:"accepted"` // the game's terms
	}
	if !bind(c, &req) {
		return
	}
	terms, err := h.games.Terms(req.Software)
	if err != nil {
		fail(c, err)
		return
	}
	if !req.Accepted {
		c.JSON(http.StatusBadRequest, gin.H{"error": "accept " + terms.Name + " first"})
		return
	}
	s, err := h.games.Create(c.Request.Context(), store.NewServer{
		Name: req.Name, Software: req.Software, Version: req.Version, MemoryMB: req.MemoryMB, MaxPlayers: req.MaxPlayers, Options: req.Options,
	})
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, s)
}

func (h *handlers) server(c *gin.Context) {
	s, err := h.games.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, s)
}

func (h *handlers) updateServer(c *gin.Context) {
	var patch store.ServerPatch
	if !bind(c, &patch) {
		return
	}
	s, err := h.games.Update(c.Request.Context(), c.Param("id"), patch)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, s)
}

func (h *handlers) startServer(c *gin.Context) {
	accepted(c, h.games.Start(c.Request.Context(), c.Param("id"), c.GetString("username")))
}
func (h *handlers) stopServer(c *gin.Context) {
	accepted(c, h.games.Stop(c.Request.Context(), c.Param("id"), c.GetString("username")))
}
func (h *handlers) deleteServer(c *gin.Context) {
	accepted(c, h.games.Delete(c.Request.Context(), c.Param("id")))
}

func (h *handlers) wake(c *gin.Context) {
	var req struct {
		Address string `json:"address"`
		Player  string `json:"player"`
	}
	if !bind(c, &req) {
		return
	}
	coming, err := h.games.Wake(c.Request.Context(), req.Address, req.Player)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"coming": coming})
}

// accepted answers a task that goes on in the background: 202, and the server's state tells the rest.
func accepted(c *gin.Context, err error) {
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{})
}
