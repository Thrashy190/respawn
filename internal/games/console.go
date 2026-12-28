package games

import (
	"context"
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Thrashy190/respawn/internal/docker"
)

// ErrNotRunning means the server has to be on for that.
var ErrNotRunning = errors.New("the server is not running")

// rcon gives the game a command through its remote console, from inside the container: that port is never published.
func (m *Manager) rcon(ctx context.Context, id string, command ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	s, err := m.store.Server(ctx, id)
	if err != nil {
		return "", err
	}
	out, err := m.docker.Exec(ctx, s.Container, append([]string{"rcon-cli", "--"}, command...)...)
	if errors.Is(err, docker.ErrNoContainer) {
		return "", ErrNotRunning
	}
	return strings.TrimSpace(Plain(out)), err
}

// colours are Minecraft's (§a) and the terminal's (ESC[0m) marks.
var colours = regexp.MustCompile("§.|\x1b\\[[0-9;]*[A-Za-z]")

// Plain takes the colour marks out of what the game writes.
func Plain(s string) string { return colours.ReplaceAllString(s, "") }

// Command runs what someone typed in the console and returns the game's answer.
func (m *Manager) Command(ctx context.Context, id, command string) (string, error) {
	if _, err := m.store.Server(ctx, id); err != nil {
		return "", err
	}
	command = strings.TrimPrefix(strings.TrimSpace(command), "/")
	name, _, _ := strings.Cut(command, " ")
	switch {
	case command == "" || len(command) > 1000 || strings.ContainsAny(command, "\r\n"):
		return "", invalid("write one command")
	case strings.EqualFold(name, "stop") || strings.EqualFold(name, "restart"):
		// Docker would take it for a crash and start it again
		return "", invalid("use the panel's buttons to stop the server")
	case strings.EqualFold(name, "whitelist") || strings.EqualFold(name, "op") || strings.EqualFold(name, "deop"):
		return "", invalid("use the Players tab: it is what counts when the server starts")
	}
	return m.rcon(ctx, id, command)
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
	Count int      `json:"count"`
	Names []string `json:"names"`
}

type online struct {
	*Online
	at time.Time
}

// The game says "There are 2 of a max of 10 players online: Ada, Grace".
var listRule = regexp.MustCompile(`There are (\d+) of a max(?: of)? \d+ players online:?\s*(.*)`)

// whoIsOnline asks the game, at most every 10 seconds. It returns nil when the game does not say.
func (m *Manager) whoIsOnline(ctx context.Context, id string) *Online {
	m.mu.Lock()
	last := m.online[id]
	m.mu.Unlock()
	if time.Since(last.at) < 10*time.Second {
		return last.Online
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var now *Online
	if out, err := m.rcon(ctx, id, "list"); err == nil {
		now = parseOnline(out)
	}
	m.mu.Lock()
	m.online[id] = online{now, time.Now()}
	m.mu.Unlock()
	return now
}

func parseOnline(answer string) *Online {
	found := listRule.FindStringSubmatch(answer)
	if found == nil {
		return nil
	}
	n, _ := strconv.Atoi(found[1])
	out := &Online{Count: n, Names: []string{}}
	for name := range strings.SplitSeq(found[2], ",") {
		if name = strings.TrimSpace(name); name != "" {
			out.Names = append(out.Names, name)
		}
	}
	return out
}
