package games

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/Thrashy190/respawn/internal/docker"
	"github.com/Thrashy190/respawn/internal/events"
)

func TestNews(t *testing.T) {
	m, d := newTestManager(t)
	var mu sync.Mutex
	var told []events.Event
	m.cfg.Tell = func(e events.Event) { mu.Lock(); told = append(told, e); mu.Unlock() }
	want := func(names ...string) {
		t.Helper()
		m.tasks.Wait()
		var got []string
		for _, e := range told {
			got = append(got, e.Name)
			if e.Target == "" || e.Message == "" {
				t.Errorf("%s does not say what about: %+v", e.Name, e)
			}
		}
		if !slices.Equal(got, names) {
			t.Fatalf("told %v, want %v", got, names)
		}
		told = nil
	}
	ctx := context.Background()
	s := startedServer(t, m)
	want("server.started")
	server, err := m.store.Server(ctx, s.ID) // its container got its name when it started
	if err != nil {
		t.Fatal(err)
	}

	is := func(state, health string, restarts int) {
		d.set(server.Container, docker.Container{State: state, Health: health, Restarts: restarts})
	}
	is("running", "healthy", 4)
	last := m.lookForCrashes(ctx, nil)
	want() // from before Respawn started
	is("restarting", "", 6)
	last = m.lookForCrashes(ctx, last)
	want("server.crashed")
	last = m.lookForCrashes(ctx, last)
	want()
	is("running", "unhealthy", 6)
	last = m.lookForCrashes(ctx, last)
	last = m.lookForCrashes(ctx, last)
	want("server.unhealthy")
	is("running", "healthy", 1) // started again, and closed once since
	m.lookForCrashes(ctx, last)
	want("server.crashed")

	if err := m.Stop(ctx, s.ID, "ana"); err != nil {
		t.Fatal(err)
	}
	m.tasks.Wait()
	if len(told) != 1 || told[0].Actor != "ana" {
		t.Errorf("told %+v, want that ana stopped it", told)
	}
	want("server.stopped")
	d.createErr = errors.New("no space")
	if err := m.Start(ctx, s.ID, "ana"); err != nil {
		t.Fatal(err)
	}
	want("server.start_failed")
}
