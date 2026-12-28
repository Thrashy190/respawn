package games

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/Thrashy190/respawn/internal/store"
)

var playerRule = regexp.MustCompile(`^[A-Za-z0-9_]{1,16}$`)

// findPlayer asks Mojang who has that name. The uuid stays the same when they change it.
func (c *Catalog) findPlayer(ctx context.Context, name string) (store.Player, error) {
	if !playerRule.MatchString(name) {
		return store.Player{}, invalid("a Minecraft name has up to 16 letters, numbers and _")
	}
	var res struct{ ID, Name string }
	err := getJSON(ctx, c.client, c.Profiles+name, &res)
	var status *statusError
	if errors.As(err, &status) && (status.code == http.StatusNotFound || status.code == http.StatusNoContent) {
		return store.Player{}, invalid("no Minecraft Java account is called %s", name)
	}
	if err != nil {
		return store.Player{}, fmt.Errorf("ask Mojang about %s: %w", name, err)
	}
	return store.Player{UUID: res.ID, Name: res.Name}, nil
}

func (m *Manager) Players(ctx context.Context, id string) ([]store.Player, error) {
	return m.store.Players(ctx, id)
}

// AddPlayer lets someone in, at once when the server is on.
func (m *Manager) AddPlayer(ctx context.Context, id, name string) error {
	if _, err := m.store.Server(ctx, id); err != nil {
		return err
	}
	p, err := m.catalog.findPlayer(ctx, strings.TrimSpace(name))
	if err != nil {
		return err
	}
	// Adding someone again must not take their op away
	list, err := m.store.Players(ctx, id)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(list, func(q store.Player) bool { return strings.ReplaceAll(q.UUID, "-", "") == p.UUID }) {
		return invalid("%s is already on the list", p.Name)
	}
	if err := m.store.SetPlayer(ctx, id, p); err != nil {
		return err
	}
	m.tell(ctx, id, "whitelist", "add", p.Name)
	return nil
}

// RemovePlayer keeps someone out, and throws them out when they are playing.
func (m *Manager) RemovePlayer(ctx context.Context, id, uuid string) error {
	p, err := m.store.DeletePlayer(ctx, id, uuid)
	if err != nil {
		return err
	}
	if p.Op {
		m.tell(ctx, id, "deop", p.Name)
	}
	m.tell(ctx, id, "whitelist", "remove", p.Name)
	return nil
}

// SetOp gives or takes the game's own admin commands.
func (m *Manager) SetOp(ctx context.Context, id, uuid string, op bool) error {
	list, err := m.store.Players(ctx, id)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(list, func(p store.Player) bool { return p.UUID == uuid })
	if i < 0 {
		return store.ErrNotFound
	}
	p := list[i]
	p.Op = op
	if err := m.store.SetPlayer(ctx, id, p); err != nil {
		return err
	}
	if op {
		m.tell(ctx, id, "op", p.Name)
	} else {
		m.tell(ctx, id, "deop", p.Name)
	}
	return nil
}

// tell passes a change on to a server that is on. One that is off reads the lists when it starts.
func (m *Manager) tell(ctx context.Context, id string, command ...string) {
	if _, err := m.rcon(ctx, id, command...); err != nil && !errors.Is(err, ErrNotRunning) {
		slog.Warn("the server did not take a change: it will when it starts again", "id", id, "command", command[0], "err", err)
	}
}
