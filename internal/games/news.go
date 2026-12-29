package games

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/Thrashy190/respawn/internal/events"
	"github.com/Thrashy190/respawn/internal/store"
)

// What Respawn tells another system, when RESPAWN_EVENTS_URL names one. docs/configuration.md lists it all.

func (m *Manager) tell(e events.Event) {
	if m.cfg.Tell != nil {
		m.cfg.Tell(e)
	}
}

// tellDone says that someone started or stopped a server.
func (m *Manager) tellDone(what string, s store.Server, by string) {
	m.tell(events.Event{Type: "activity", Name: "server." + what, Message: fmt.Sprintf("%s %s: %s", s.Name, what, by), Actor: by, Target: s.Name})
}

// failures names what did not work, by what was being done.
var failures = map[string]string{
	"preparing": "server.start_failed", "stopping": "server.stop_failed", "deleting": "server.delete_failed",
	"backing up": "server.backup_failed", "restoring": "server.restore_failed",
}

func (m *Manager) tellFailed(id, what string, err error) {
	if m.cfg.Tell == nil || m.ctx.Err() != nil { // Respawn itself is stopping
		return
	}
	name := id
	if s, err := m.store.Server(m.ctx, id); err == nil {
		name = s.Name
	}
	m.tell(events.Event{Type: "error", Name: failures[what], Message: fmt.Sprintf("%s: %s: %v", name, what, err), Target: name, Fingerprint: id})
}

// seen is how a server was the last time watchCrashes looked.
type seen struct {
	restarts  int
	unhealthy bool
}

// watchCrashes looks at every server twice a minute until ctx ends. Docker starts by itself one that closes, so what
// tells a crash is that it did.
func (m *Manager) watchCrashes(ctx context.Context) {
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()
	last := m.lookForCrashes(ctx, nil)
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			last = m.lookForCrashes(ctx, last)
		}
	}
}

// lookForCrashes tells what changed since last, which it returns anew. With no last it only takes note: those crashes
// may have been told before Respawn started again.
func (m *Manager) lookForCrashes(ctx context.Context, last map[string]seen) map[string]seen {
	servers, err := m.store.Servers(ctx)
	if err != nil {
		slog.Error("look for crashes", "err", err)
		return last
	}
	next := map[string]seen{}
	for _, s := range servers {
		c, err := m.docker.Inspect(ctx, s.Container)
		if err != nil {
			continue // not made yet, or Docker does not answer
		}
		now, before := seen{c.Restarts, c.State == "running" && c.Health == "unhealthy"}, last[s.ID]
		next[s.ID] = now
		if last == nil {
			continue
		}
		if now.restarts < before.restarts {
			before.restarts = 0 // another container: it was started again
		}
		e := events.Event{Type: "error", Target: s.Name, Fingerprint: s.ID}
		if n := now.restarts - before.restarts; n > 0 {
			e.Name, e.Message = "server.crashed", s.Name+" closed by itself and is starting again"
			e.Fields = map[string]any{"times": n, "restarts": now.restarts}
			if c.State != "running" { // once it is on again, Docker has forgotten how it ended
				e.Fields["exitCode"], e.Fields["outOfMemory"] = c.ExitCode, c.OOMKilled
			}
			m.tell(e)
		} else if now.unhealthy && !before.unhealthy {
			e.Name, e.Message = "server.unhealthy", s.Name+" is on but does not answer players"
			m.tell(e)
		}
	}
	return next
}
