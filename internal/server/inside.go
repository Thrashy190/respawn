package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Thrashy190/respawn/internal/docker"
	"github.com/Thrashy190/respawn/internal/games"
)

// What happens inside a server: its console, players, mods and backups.

// console sends the log as server-sent events: a response that does not end, with a message for each line. The
// browser's EventSource opens it again by itself when it is cut.
func (h *handlers) console(c *gin.Context) {
	c.Header("Content-Type", "text/event-stream")
	c.Header("X-Accel-Buffering", "no") // nginx would keep the lines to itself
	w := &events{w: c.Writer}
	w.send("retry: 3000\n\n")

	// Something now and then, or a proxy closes a connection that looks dead
	alive := time.NewTicker(20 * time.Second)
	defer alive.Stop()
	done := make(chan struct{})
	defer close(done)
	go func() {
		for {
			select {
			case <-done:
				return
			case <-alive.C:
				w.send(": alive\n\n")
			}
		}
	}()

	err := h.games.Console(c.Request.Context(), c.Param("id"), w)
	if err != nil && c.Request.Context().Err() == nil && !errors.Is(err, docker.ErrNoContainer) {
		slog.Info("a console closed", "id", c.Param("id"), "err", err)
	}
	w.close()
}

// events is a writer that sends each line as an event.
type events struct {
	mu     sync.Mutex
	w      gin.ResponseWriter
	rest   []byte // a line without its end yet
	closed bool
}

func (e *events) send(s string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.closed {
		_, _ = e.w.WriteString(s)
		e.w.Flush()
	}
}

// close stops the ticker's goroutine from writing to a response that ended.
func (e *events) close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.closed = true
}

func (e *events) Write(p []byte) (int, error) {
	e.rest = append(e.rest, p...)
	var out bytes.Buffer
	for {
		line, rest, found := bytes.Cut(e.rest, []byte("\n"))
		if !found {
			break
		}
		e.rest = rest
		if bytes.Contains(line, []byte("Thread RCON Client ")) {
			continue // Respawn itself, asking who is playing
		}
		text, _ := json.Marshal(games.Plain(string(bytes.TrimRight(line, "\r"))))
		fmt.Fprintf(&out, "data: %s\n\n", text)
	}
	if out.Len() > 0 {
		e.send(out.String())
	}
	return len(p), nil
}

func (h *handlers) command(c *gin.Context) {
	var req struct {
		Command string `json:"command"`
	}
	if !bind(c, &req) {
		return
	}
	answer, err := h.games.Command(c.Request.Context(), c.Param("id"), req.Command)
	if err != nil {
		fail(c, err)
		return
	}
	slog.Info("console command", "by", c.GetString("username"), "server", c.Param("id"), "command", req.Command)
	c.JSON(http.StatusOK, gin.H{"answer": answer})
}

func (h *handlers) listPlayers(c *gin.Context) {
	list, err := h.games.Players(c.Request.Context(), c.Param("id"))
	answer(c, list, err)
}

func (h *handlers) addPlayer(c *gin.Context) {
	var req struct {
		Name string `json:"name"`
	}
	if bind(c, &req) {
		answer(c, gin.H{}, h.games.AddPlayer(c.Request.Context(), c.Param("id"), req.Name))
	}
}

func (h *handlers) setOp(c *gin.Context) {
	var req struct {
		Op bool `json:"op"`
	}
	if bind(c, &req) {
		answer(c, gin.H{}, h.games.SetOp(c.Request.Context(), c.Param("id"), c.Param("uuid"), req.Op))
	}
}

func (h *handlers) removePlayer(c *gin.Context) {
	answer(c, gin.H{}, h.games.RemovePlayer(c.Request.Context(), c.Param("id"), c.Param("uuid")))
}

func (h *handlers) listMods(c *gin.Context) {
	list, err := h.games.Mods(c.Request.Context(), c.Param("id"))
	answer(c, list, err)
}

func (h *handlers) searchMods(c *gin.Context) {
	list, err := h.games.SearchMods(c.Request.Context(), c.Param("id"), c.Query("q"))
	answer(c, list, err)
}

func (h *handlers) addMod(c *gin.Context) {
	var req struct {
		ProjectID string `json:"projectId"`
	}
	if bind(c, &req) {
		answer(c, gin.H{}, h.games.AddMod(c.Request.Context(), c.Param("id"), req.ProjectID))
	}
}

func (h *handlers) removeMod(c *gin.Context) {
	answer(c, gin.H{}, h.games.RemoveMod(c.Request.Context(), c.Param("id"), c.Param("project")))
}

func (h *handlers) listBackups(c *gin.Context) {
	list, err := h.games.Backups(c.Request.Context(), c.Param("id"))
	answer(c, list, err)
}

func (h *handlers) createBackup(c *gin.Context) {
	accepted(c, h.games.CreateBackup(c.Request.Context(), c.Param("id")))
}

func (h *handlers) restoreBackup(c *gin.Context) {
	accepted(c, h.games.Restore(c.Request.Context(), c.Param("id"), c.Param("backup")))
}

func (h *handlers) deleteBackup(c *gin.Context) {
	answer(c, gin.H{}, h.games.DeleteBackup(c.Request.Context(), c.Param("id"), c.Param("backup")))
}

func (h *handlers) backupFile(c *gin.Context) {
	b, path, err := h.games.BackupFile(c.Request.Context(), c.Param("id"), c.Param("backup"))
	if err != nil {
		fail(c, err)
		return
	}
	c.FileAttachment(path, "respawn-"+b.CreatedAt.UTC().Format("2006-01-02-1504")+".tar.gz")
}

func answer(c *gin.Context, v any, err error) {
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, v)
}
