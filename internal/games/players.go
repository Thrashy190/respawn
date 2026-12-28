package games

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"

	"github.com/Thrashy190/respawn/internal/store"
)

func (m *Manager) Players(ctx context.Context, id string) ([]store.Player, error) {
	return m.store.Players(ctx, id)
}

// AddPlayer lets someone in, at once when the server is on.
func (m *Manager) AddPlayer(ctx context.Context, id, name string) error {
	k, err := m.kindOf(ctx, id)
	if err != nil {
		return err
	}
	p, err := k.edition.FindPlayer(ctx, strings.TrimSpace(name))
	if err != nil {
		return err
	}
	// Adding someone again must not take their op away
	list, err := m.store.Players(ctx, id)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(list, func(q store.Player) bool {
		return strings.ReplaceAll(q.UUID, "-", "") == strings.ReplaceAll(p.UUID, "-", "")
	}) {
		return Invalid("%s is already on the list", p.Name)
	}
	if err := m.store.SetPlayer(ctx, id, p); err != nil {
		return err
	}
	tell(id, k.edition.Allow(ctx, shell{m, id}, p, true))
	return nil
}

// RemovePlayer keeps someone out, and throws them out when they are playing.
func (m *Manager) RemovePlayer(ctx context.Context, id, uuid string) error {
	k, err := m.kindOf(ctx, id)
	if err != nil {
		return err
	}
	p, err := m.store.DeletePlayer(ctx, id, uuid)
	if err != nil {
		return err
	}
	if p.Op {
		tell(id, k.edition.SetOp(ctx, shell{m, id}, p, false))
	}
	tell(id, k.edition.Allow(ctx, shell{m, id}, p, false))
	return nil
}

// SetOp gives or takes the game's own admin commands.
func (m *Manager) SetOp(ctx context.Context, id, uuid string, op bool) error {
	k, err := m.kindOf(ctx, id)
	if err != nil {
		return err
	}
	if !k.edition.Traits().Operators {
		return Invalid("%s has no operators to set here", k.Name)
	}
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
	tell(id, k.edition.SetOp(ctx, shell{m, id}, p, op))
	return nil
}

// kindOf is what a server runs.
func (m *Manager) kindOf(ctx context.Context, id string) (kind, error) {
	s, err := m.store.Server(ctx, id)
	if err != nil {
		return kind{}, err
	}
	return m.kind(s.Software)
}

// tell looks at how passing a change on to the game went. A server that is off reads the lists when it starts.
func tell(id string, err error) {
	if err != nil && !errors.Is(err, ErrNotRunning) {
		slog.Warn("the server did not take a change: it will when it starts again", "id", id, "err", err)
	}
}
