package games

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/Thrashy190/respawn/internal/docker"
	"github.com/Thrashy190/respawn/internal/store"
)

func TestIdleServersTurnOff(t *testing.T) {
	m, d := newTestManager(t)
	ctx := context.Background()
	s := startedServer(t, m)
	if s.IdleMinutes != 15 || !s.Wake {
		t.Errorf("a new server has %d minutes, wake %v", s.IdleMinutes, s.Wake)
	}
	now := time.Now()
	empty := map[string]time.Time{}
	after := func(minutes int) string {
		t.Helper()
		empty = m.stopIdle(ctx, now.Add(time.Duration(minutes)*time.Minute), empty)
		m.tasks.Wait()
		got, err := m.Get(ctx, s.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got.State
	}
	for _, minute := range []int{0, 20} {
		if got := after(minute); got != "running" {
			t.Fatalf("with someone playing it is %s", got)
		}
	}
	d.nobody = true
	for _, minute := range []int{21, 35} {
		if got := after(minute); got != "running" {
			t.Fatalf("empty for %d minutes it is %s", minute-21, got)
		}
	}
	d.nobody = false // someone came just in time, so the count starts again
	after(36)
	d.nobody = true
	for _, minute := range []int{37, 51} {
		if got := after(minute); got != "running" {
			t.Fatalf("at minute %d it is %s", minute, got)
		}
	}
	// Not in the middle of something else
	if err := m.begin(s.ID, "backing up"); err != nil {
		t.Fatal(err)
	}
	after(52)
	m.end(s.ID, nil)
	if got := after(53); got != "stopped" {
		t.Errorf("empty for 16 minutes it is %s", got)
	}

	never := 0
	if _, err := m.Update(ctx, s.ID, store.ServerPatch{IdleMinutes: &never}); err != nil {
		t.Fatal(err)
	}
	s, _ = m.Get(ctx, s.ID) // its container got its name when it started
	d.set(s.Container, docker.Container{State: "running", Health: "healthy"})
	after(60)
	if got := after(6000); got != "running" {
		t.Errorf("told to stay on, it is %s", got)
	}
	wrong := 1441
	if _, err := m.Update(ctx, s.ID, store.ServerPatch{IdleMinutes: &wrong}); err == nil {
		t.Error("took 1441 minutes")
	}
}

func TestPlayersWakeTheirServer(t *testing.T) {
	m, d := newTestManager(t)
	m.cfg.Domain, m.cfg.RoutesFile = "play.example.com", filepath.Join(t.TempDir(), "routes.json")
	ctx := context.Background()
	s, err := m.Create(ctx, newServer())
	if err != nil {
		t.Fatal(err)
	}
	if err := m.store.SetPlayer(ctx, s.ID, store.Player{UUID: "853c80ef3c3749fdaa49938b674adae6", Name: "Ada"}); err != nil {
		t.Fatal(err)
	}
	wake := func(address, player string) bool {
		t.Helper()
		coming, err := m.Wake(ctx, address, player)
		if err != nil {
			t.Fatal(err)
		}
		m.tasks.Wait()
		return coming
	}
	const address = "survival.play.example.com"
	if wake(address, "Bob") || wake("other.play.example.com", "Ada") {
		t.Error("woke for someone else")
	}
	no, yes := false, true
	if _, err := m.Update(ctx, s.ID, store.ServerPatch{Wake: &no}); err != nil {
		t.Fatal(err)
	}
	if wake(address, "Ada") || len(d.containers) != 0 {
		t.Error("woke though its settings say no")
	}
	if _, err := m.Update(ctx, s.ID, store.ServerPatch{Wake: &yes}); err != nil {
		t.Fatal(err)
	}
	if !wake(address, "ada") {
		t.Error("did not wake for its player")
	}
	if got, _ := m.Get(ctx, s.ID); got.State != "running" {
		t.Errorf("woken, it is %s", got.State)
	}
	if !wake(address, "Ada") {
		t.Error("already on, it says it is not coming")
	}
}
