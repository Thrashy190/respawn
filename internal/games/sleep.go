package games

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/Thrashy190/respawn/internal/store"
)

// watchIdle turns off the servers nobody plays on, until ctx ends.
func (m *Manager) watchIdle(ctx context.Context) {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	empty := map[string]time.Time{}
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tick.C:
			empty = m.stopIdle(ctx, now, empty)
		}
	}
}

// stopIdle stops the servers that have been empty for as long as their settings say. empty is since when each one is,
// as the last call returned it. A server that does not say who is playing counts as in use.
func (m *Manager) stopIdle(ctx context.Context, now time.Time, empty map[string]time.Time) map[string]time.Time {
	servers, err := m.store.Servers(ctx)
	if err != nil {
		slog.Error("look for idle servers", "err", err)
		return empty
	}
	next := map[string]time.Time{}
	for _, s := range servers {
		if s.IdleMinutes == 0 || !m.isEmpty(ctx, s) {
			continue
		}
		since, ok := empty[s.ID]
		if !ok {
			since = now
		}
		next[s.ID] = since
		if now.Sub(since) < time.Duration(s.IdleMinutes)*time.Minute {
			continue
		}
		if err := m.Stop(ctx, s.ID, "Respawn, with nobody playing"); err != nil {
			slog.Info("idle server left on for now", "id", s.ID, "err", err) // a backup, most likely
			continue
		}
		slog.Info("turning off an idle server", "id", s.ID, "minutes", s.IdleMinutes)
		delete(next, s.ID)
	}
	return next
}

// isEmpty says whether the server is on, ready and sure to have nobody in it.
func (m *Manager) isEmpty(ctx context.Context, s store.Server) bool {
	k, err := m.kind(s.Software)
	if err != nil {
		return false
	}
	c, err := m.docker.Inspect(ctx, s.Container)
	if err != nil || c.State != "running" || c.Health != "healthy" {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	on, err := k.edition.Online(ctx, shell{m, s.ID})
	return err == nil && on != nil && on.Count == 0
}

// Wake turns on the server at that address because one of its players wants to join, and says whether it is coming.
// Nobody has proved who they are at this point, so a name on the server's list gets it started and nothing else: the
// game itself checks the account of whoever joins.
func (m *Manager) Wake(ctx context.Context, address, player string) (bool, error) {
	if m.cfg.Domain == "" {
		return false, nil
	}
	servers, err := m.store.Servers(ctx)
	if err != nil {
		return false, err
	}
	i := slices.IndexFunc(servers, func(s store.Server) bool {
		k, ok := m.kinds[s.Software]
		return ok && k.edition.Traits().ByName && s.Wake && label(s)+"."+m.cfg.Domain == address
	})
	if i < 0 {
		return false, nil
	}
	s := servers[i]
	players, err := m.store.Players(ctx, s.ID)
	if err != nil {
		return false, err
	}
	if !slices.ContainsFunc(players, func(p store.Player) bool { return strings.EqualFold(p.Name, player) }) {
		return false, nil
	}
	switch m.status(ctx, s).State {
	case "preparing", "starting", "running":
		return true, nil
	case "stopped":
		err := m.Start(ctx, s.ID, player)
		if errors.Is(err, ErrBusy) {
			return false, nil
		}
		if err == nil {
			slog.Info("a player turned a server on", "id", s.ID, "player", player)
		}
		return err == nil, err
	}
	return false, nil
}
