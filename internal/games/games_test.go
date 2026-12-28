package games

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Thrashy190/respawn/internal/docker"
	"github.com/Thrashy190/respawn/internal/store"
	"github.com/Thrashy190/respawn/internal/store/storetest"
)

// fakeDocker keeps containers in memory.
type fakeDocker struct {
	mu         sync.Mutex
	containers map[string]docker.Container
	specs      map[string]docker.Spec
	volumes    map[string]bool
	hold       chan struct{} // when set, downloading an image waits for it
	createErr  error
}

func newFakeDocker() *fakeDocker {
	return &fakeDocker{containers: map[string]docker.Container{}, specs: map[string]docker.Spec{}, volumes: map[string]bool{}}
}

func (f *fakeDocker) EnsureImage(context.Context, string) error {
	if f.hold != nil {
		<-f.hold
	}
	return nil
}
func (f *fakeDocker) EnsureNetwork(context.Context, string) error { return nil }
func (f *fakeDocker) CreateVolume(_ context.Context, name, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.volumes[name] = true
	return nil
}
func (f *fakeDocker) RemoveVolume(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.volumes, name)
	return nil
}
func (f *fakeDocker) Create(_ context.Context, s docker.Spec) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.createErr != nil {
		return f.createErr
	}
	f.containers[s.Name], f.specs[s.Name] = docker.Container{State: "created"}, s
	return nil
}
func (f *fakeDocker) set(name string, c docker.Container) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.containers[name] = c
}
func (f *fakeDocker) Start(_ context.Context, name string) error {
	f.set(name, docker.Container{State: "running", Health: "healthy"})
	return nil
}
func (f *fakeDocker) Stop(_ context.Context, name string, _ time.Duration) error {
	f.set(name, docker.Container{State: "exited"})
	return nil
}
func (f *fakeDocker) Remove(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.containers, name)
	return nil
}
func (f *fakeDocker) Inspect(_ context.Context, name string) (docker.Container, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.containers[name]
	if !ok {
		return c, docker.ErrNoContainer
	}
	return c, nil
}

// fakeCatalog answers like the projects' own services, from this machine.
func fakeCatalog(t *testing.T) *Catalog {
	mux := http.NewServeMux()
	answer := func(path, body string) {
		mux.HandleFunc(path, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) })
	}
	answer("/mojang", `{"versions":[{"id":"26.4.1"},{"id":"26.4.1-rc-4"},{"id":"1.21.11"},{"id":"1.8.9"}]}`)
	answer("/paper", `{"versions":{"1.21":["1.21.9","1.21.11","1.21.11-rc3"],"26.4":["26.4.1","26.4"],"1.16":["1.16.5"]}}`)
	answer("/fabric", `[{"version":"26.4.1","stable":true},{"version":"26.4-pre-3","stable":false}]`)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c := NewCatalog()
	c.Mojang, c.Paper, c.Fabric = srv.URL+"/mojang", srv.URL+"/paper", srv.URL+"/fabric"
	return c
}

func newTestManager(t *testing.T) (*Manager, *fakeDocker) {
	d := newFakeDocker()
	m := NewManager(storetest.Open(t), d, fakeCatalog(t), Config{FirstPort: 25565, LastPort: 25570, MaxMemoryMB: 8192, Network: "test"})
	t.Cleanup(m.Close)
	return m, d
}

func newServer() store.NewServer {
	return store.NewServer{Name: "Survival", Software: "paper", Version: "1.21.11", MemoryMB: 2048, MaxPlayers: 10}
}

func TestCatalog(t *testing.T) {
	c := fakeCatalog(t)
	got, err := c.Versions(context.Background(), "paper")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"26.4.1", "26.4", "1.21.11", "1.21.9"}; !slices.Equal(got, want) {
		t.Errorf("Versions = %v, want %v", got, want)
	}
	if _, err := c.Versions(context.Background(), "bukkit"); err == nil {
		t.Error("an unknown software was accepted")
	}
}

func TestJavaFor(t *testing.T) {
	for version, want := range map[string]string{
		"1.17": "java17", "1.20.4": "java17", "1.20.5": "java21", "1.21": "java21", "1.21.11": "java21", "26.1.1": "java25", "26.4.1": "java25",
	} {
		if got := javaFor(version); got != want {
			t.Errorf("javaFor(%s) = %s, want %s", version, got, want)
		}
	}
}

func TestLife(t *testing.T) {
	m, d := newTestManager(t)
	ctx := context.Background()
	s, err := m.Create(ctx, newServer())
	if err != nil {
		t.Fatal(err)
	}
	if s.State != "stopped" {
		t.Errorf("a new server is %s", s.State)
	}

	d.hold = make(chan struct{})
	if err := m.Start(ctx, s.ID); err != nil {
		t.Fatal(err)
	}
	if s, _ = m.Get(ctx, s.ID); s.State != "preparing" {
		t.Errorf("while downloading it is %s, want preparing", s.State)
	}
	if err := m.Stop(ctx, s.ID); !errors.Is(err, ErrBusy) {
		t.Errorf("stopping while it prepares gave %v, want ErrBusy", err)
	}
	close(d.hold)
	m.tasks.Wait()
	if s, _ = m.Get(ctx, s.ID); s.State != "running" {
		t.Errorf("after starting it is %s", s.State)
	}
	spec := d.specs[containerName(s.ID)]
	if spec.MemoryMB != 2048+overheadMB || spec.HostPort != 25565 || !slices.Contains(spec.Env, "ONLINE_MODE=TRUE") {
		t.Errorf("odd container: %+v", spec)
	}

	if err := m.Delete(ctx, s.ID); err != nil {
		t.Fatal(err)
	}
	m.tasks.Wait()
	if _, err := m.Get(ctx, s.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("after deleting it: %v", err)
	}
	if len(d.volumes) != 0 || len(d.containers) != 0 {
		t.Errorf("left behind: %v %v", d.volumes, d.containers)
	}
}

func TestFailuresAreShown(t *testing.T) {
	m, d := newTestManager(t)
	ctx := context.Background()
	s, err := m.Create(ctx, newServer())
	if err != nil {
		t.Fatal(err)
	}
	d.createErr = errors.New("port is already allocated")
	if err := m.Start(ctx, s.ID); err != nil {
		t.Fatal(err)
	}
	m.tasks.Wait()
	if s, _ = m.Get(ctx, s.ID); s.State != "stopped" || !strings.Contains(s.Problem, "already allocated") {
		t.Errorf("state %s, problem %q", s.State, s.Problem)
	}

	d.set(containerName(s.ID), docker.Container{State: "restarting", ExitCode: 137})
	d.createErr = nil
	m.failed = map[string]string{}
	if s, _ = m.Get(ctx, s.ID); s.State != "crashing" || !strings.Contains(s.Problem, "memory") {
		t.Errorf("state %s, problem %q", s.State, s.Problem)
	}
}

func TestWrongSettings(t *testing.T) {
	m, _ := newTestManager(t)
	ctx := context.Background()
	for name, change := range map[string]func(*store.NewServer){
		"name":     func(s *store.NewServer) { s.Name = "x\nOPS=eve" },
		"memory":   func(s *store.NewServer) { s.MemoryMB = 64000 },
		"version":  func(s *store.NewServer) { s.Version = "1.21.11-rc3" },
		"software": func(s *store.NewServer) { s.Software = "bukkit" },
	} {
		in := newServer()
		change(&in)
		var wrong *InvalidError
		if _, err := m.Create(ctx, in); !errors.As(err, &wrong) {
			t.Errorf("wrong %s gave %v", name, err)
		}
	}
	s, err := m.Create(ctx, newServer())
	if err != nil {
		t.Fatal(err)
	}
	older, newer := "1.21.9", "26.4.1"
	if _, err := m.Update(ctx, s.ID, store.ServerPatch{Version: &older}); err == nil {
		t.Error("going back a version was accepted")
	}
	if s, err = m.Update(ctx, s.ID, store.ServerPatch{Version: &newer}); err != nil || s.Version != newer {
		t.Errorf("update = %+v, %v", s, err)
	}
}
