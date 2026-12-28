package games

import (
	"context"
	"errors"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/Thrashy190/respawn/internal/docker"
)

// ErrNotRunning means the server has to be on for that.
var ErrNotRunning = errors.New("the server is not running")

// notRunning is err in words the panel understands.
func notRunning(err error) error {
	if errors.Is(err, docker.ErrNoContainer) {
		return ErrNotRunning
	}
	return err
}

// colours are Minecraft's (§a) and the terminal's (ESC[0m) marks.
var colours = regexp.MustCompile("§.|\x1b\\[[0-9;]*[A-Za-z]")

// Plain takes the colour marks out of what the game writes.
func Plain(s string) string { return colours.ReplaceAllString(s, "") }

// Command runs what someone typed in the console and returns the game's answer.
func (m *Manager) Command(ctx context.Context, id, command string) (string, error) {
	s, err := m.store.Server(ctx, id)
	if err != nil {
		return "", err
	}
	k, err := m.kind(s.Software)
	if err != nil {
		return "", err
	}
	command = strings.TrimPrefix(strings.TrimSpace(command), "/")
	if command == "" || len(command) > 1000 || strings.ContainsAny(command, "\r\n") {
		return "", Invalid("write one command")
	}
	name, _, _ := strings.Cut(command, " ")
	if err := k.edition.Refuse(strings.ToLower(name)); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := k.edition.Command(ctx, shell{m, id}, command)
	return strings.TrimSpace(Plain(out)), err
}

// Console writes the server's log to w, and keeps writing until ctx ends, the server stops or Respawn does.
func (m *Manager) Console(ctx context.Context, id string, w io.Writer) error {
	s, err := m.store.Server(ctx, id)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(m.watch, cancel)()
	return m.docker.Logs(ctx, s.Container, 300, w)
}

// CloseConsoles ends every Console.
func (m *Manager) CloseConsoles() { m.unwatch() }

// Online is who is playing.
type Online struct {
	Count int `json:"count"`
	// Names is empty when the game only says how many.
	Names []string `json:"names"`
}

type online struct {
	*Online
	at time.Time
}

// whoIsOnline asks the game, at most every 10 seconds. It returns nil when the game does not say.
func (m *Manager) whoIsOnline(ctx context.Context, k kind, id string) *Online {
	m.mu.Lock()
	last := m.online[id]
	m.mu.Unlock()
	if time.Since(last.at) < 10*time.Second {
		return last.Online
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	now, err := k.edition.Online(ctx, shell{m, id})
	if err != nil {
		now = nil
	}
	m.mu.Lock()
	m.online[id] = online{now, time.Now()}
	m.mu.Unlock()
	return now
}
