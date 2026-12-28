package games

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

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
	commands   []string          // what the game was told
	files      []byte            // the tar Export gives
	imported   map[string][]byte // container → what Import put in it
}

func newFakeDocker() *fakeDocker {
	return &fakeDocker{containers: map[string]docker.Container{}, specs: map[string]docker.Spec{}, volumes: map[string]bool{}, imported: map[string][]byte{}}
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
func (f *fakeDocker) Usage(_ context.Context, name string) (docker.Usage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.containers[name].State != "running" {
		return docker.Usage{}, docker.ErrNoContainer
	}
	return docker.Usage{CPU: 12.5, Memory: 1 << 30}, nil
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

func (f *fakeDocker) Exec(_ context.Context, name string, cmd ...string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.containers[name].State != "running" {
		return "", docker.ErrNoContainer
	}
	command := strings.Join(cmd[2:], " ") // after rcon-cli --
	f.commands = append(f.commands, command)
	if command == "list" {
		return "There are 1 of a max of 10 players online: \u00a7aAda\n", nil
	}
	return "", nil
}
func (f *fakeDocker) Logs(_ context.Context, _ string, _ int, w io.Writer) error {
	_, err := io.WriteString(w, "a line\nanother\n")
	return err
}
func (f *fakeDocker) Export(context.Context, string, string) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(f.files)), nil
}
func (f *fakeDocker) Import(_ context.Context, name, _ string, r io.Reader) error {
	b, err := io.ReadAll(r)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.imported[name] = b
	return err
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
	answer("/profiles/ada", `{"id":"853c80ef3c3749fdaa49938b674adae6","name":"Ada"}`)
	answer("/modrinth/search", `{"hits":[{"project_id":"P1","slug":"lithium","title":"Lithium","client_side":"optional"}]}`)
	answer("/modrinth/project/P1", `{"id":"P1","slug":"lithium","title":"Lithium","client_side":"required"}`)
	mux.HandleFunc("/modrinth/project/P1/version", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("game_versions") == `["1.21.11"]` {
			_, _ = w.Write([]byte(`[{"id":"v1"}]`))
			return
		}
		_, _ = w.Write([]byte(`[]`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c := NewCatalog()
	c.Mojang, c.Paper, c.Fabric = srv.URL+"/mojang", srv.URL+"/paper", srv.URL+"/fabric"
	c.Profiles, c.Modrinth = srv.URL+"/profiles/", srv.URL+"/modrinth"
	return c
}

func newTestManager(t *testing.T) (*Manager, *fakeDocker) {
	d := newFakeDocker()
	m := NewManager(storetest.Open(t), d, fakeCatalog(t), Config{FirstPort: 25565, LastPort: 25570, MaxMemoryMB: 8192, Network: "test", BackupDir: t.TempDir(), BackupEvery: time.Hour, BackupKeep: 2})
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
	spec := d.specs[containerName(s.Server)]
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

	d.set(containerName(s.Server), docker.Container{State: "restarting", ExitCode: 137})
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

// startedServer returns a server that is on.
func startedServer(t *testing.T, m *Manager) Status {
	t.Helper()
	ctx := context.Background()
	s, err := m.Create(ctx, newServer())
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Start(ctx, s.ID); err != nil {
		t.Fatal(err)
	}
	m.tasks.Wait()
	return s
}

func TestPlayers(t *testing.T) {
	m, d := newTestManager(t)
	ctx := context.Background()
	s := startedServer(t, m)

	if err := m.AddPlayer(ctx, s.ID, "ada"); err != nil {
		t.Fatal(err)
	}
	var wrong *InvalidError
	if err := m.AddPlayer(ctx, s.ID, "nobody"); !errors.As(err, &wrong) {
		t.Errorf("a name nobody has gave %v", err)
	}
	if err := m.AddPlayer(ctx, s.ID, "Ada"); !errors.As(err, &wrong) {
		t.Errorf("adding someone twice gave %v", err)
	}
	list, err := m.Players(ctx, s.ID)
	if err != nil || len(list) != 1 || list[0].Name != "Ada" {
		t.Fatalf("Players = %+v, %v", list, err)
	}
	if err := m.SetOp(ctx, s.ID, list[0].UUID, true); err != nil {
		t.Fatal(err)
	}
	if err := m.RemovePlayer(ctx, s.ID, list[0].UUID); err != nil {
		t.Fatal(err)
	}
	want := []string{"whitelist add Ada", "op Ada", "deop Ada", "whitelist remove Ada"}
	if !slices.Equal(d.commands, want) {
		t.Errorf("the game was told %q, want %q", d.commands, want)
	}
	if got, _ := m.Get(ctx, s.ID); got.Online == nil || got.Online.Count != 1 || got.Online.Names[0] != "Ada" {
		t.Errorf("online = %+v", got.Online)
	}
}

func TestListsReachTheContainer(t *testing.T) {
	spec := minecraftSpec(store.Server{Version: "26.4.1"}, []store.Player{{UUID: "u1"}, {UUID: "u2", Op: true}}, []store.Mod{{ProjectID: "P1"}, {ProjectID: "P2"}}, Config{})
	for _, want := range []string{"WHITELIST=u1,u2", "OPS=u2", "MODRINTH_PROJECTS=P1:alpha+,P2:alpha+"} {
		if !slices.Contains(spec.Env, want) {
			t.Errorf("%s is missing from %q", want, spec.Env)
		}
	}
}

func TestCommandsLeftToThePanel(t *testing.T) {
	m, d := newTestManager(t)
	ctx := context.Background()
	s := startedServer(t, m)
	for _, c := range []string{"stop", "/STOP", "whitelist off", "op eve", "say hi\nop eve", ""} {
		if _, err := m.Command(ctx, s.ID, c); err == nil {
			t.Errorf("%q was accepted", c)
		}
	}
	if _, err := m.Command(ctx, s.ID, "/say hello there"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(d.commands, []string{"say hello there"}) {
		t.Errorf("the game was told %q", d.commands)
	}
}

func tarOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	for name, text := range files {
		if err := w.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(text)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestBackupAndRestore(t *testing.T) {
	m, d := newTestManager(t)
	ctx := context.Background()
	s := startedServer(t, m)
	d.files = tarOf(t, map[string]string{"data/world/level.dat": "the old world", "data/libraries/x.jar": "big"})

	if err := m.CreateBackup(ctx, s.ID); err != nil {
		t.Fatal(err)
	}
	m.tasks.Wait()
	if want := []string{"save-off", "save-all flush", "save-on"}; !slices.Equal(d.commands, want) {
		t.Errorf("the game was told %q, want %q", d.commands, want)
	}
	list, err := m.Backups(ctx, s.ID)
	if err != nil || len(list) != 1 || list[0].SizeBytes == 0 {
		t.Fatalf("Backups = %+v, %v", list, err)
	}

	before, _ := m.store.Server(ctx, s.ID)
	if err := m.Restore(ctx, s.ID, list[0].ID); err != nil {
		t.Fatal(err)
	}
	m.tasks.Wait()
	got, _ := m.Get(ctx, s.ID)
	if got.State != "running" || got.Problem != "" || got.Volume == before.Volume {
		t.Errorf("after restoring: %+v", got)
	}
	if d.volumes[before.Volume] || !d.volumes[got.Volume] {
		t.Errorf("volumes = %v", d.volumes)
	}
	r := tar.NewReader(bytes.NewReader(d.imported[containerName(s.Server)]))
	h, err := r.Next()
	if err != nil || h.Name != "data/world/level.dat" {
		t.Fatalf("the first file restored is %+v, %v", h, err)
	}
	if _, err := r.Next(); err != io.EOF {
		t.Error("what the server downloads again was in the backup")
	}
	if list, _ = m.Backups(ctx, s.ID); len(list) != 2 || !list[0].Automatic {
		t.Errorf("no copy was kept of the world before restoring: %+v", list)
	}
}

func TestOnlyOldAutomaticBackupsGo(t *testing.T) {
	m, d := newTestManager(t)
	ctx := context.Background()
	s := startedServer(t, m)
	d.files = tarOf(t, map[string]string{"data/world/level.dat": "x"})
	if err := m.backup(ctx, s.Server, false); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		if err := m.backup(ctx, s.Server, true); err != nil {
			t.Fatal(err)
		}
	}
	list, _ := m.Backups(ctx, s.ID)
	if len(list) != 3 || list[2].Automatic {
		t.Errorf("kept %+v, want the one asked for and the last two automatic ones", list)
	}
	m.backUpDue(ctx)
	m.tasks.Wait()
	if again, _ := m.Backups(ctx, s.ID); again[0].ID != list[0].ID {
		t.Error("made another backup before its time")
	}
}

func TestMods(t *testing.T) {
	m, _ := newTestManager(t)
	ctx := context.Background()
	s, err := m.Create(ctx, newServer())
	if err != nil {
		t.Fatal(err)
	}
	if found, err := m.SearchMods(ctx, s.ID, "lith"); err != nil || len(found) != 1 || found[0].Title != "Lithium" {
		t.Errorf("search = %+v, %v", found, err)
	}
	var wrong *InvalidError
	for _, id := range []string{"P2", "../user/x", ""} {
		if err := m.AddMod(ctx, s.ID, id); !errors.As(err, &wrong) {
			t.Errorf("adding %q gave %v", id, err)
		}
	}
	if err := m.AddMod(ctx, s.ID, "P1"); err != nil {
		t.Fatal(err)
	}
	mods, err := m.Mods(ctx, s.ID)
	if err != nil || len(mods) != 1 || !mods[0].OnClient {
		t.Fatalf("Mods = %+v, %v", mods, err)
	}
	newer := "26.4.1"
	if _, err := m.Update(ctx, s.ID, store.ServerPatch{Version: &newer}); err == nil || !strings.Contains(err.Error(), "Lithium") {
		t.Errorf("a version the mod does not have gave %v", err)
	}
	if err := m.RemoveMod(ctx, s.ID, "P1"); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Update(ctx, s.ID, store.ServerPatch{Version: &newer}); err != nil {
		t.Errorf("without the mod: %v", err)
	}

	in := newServer()
	in.Name, in.Software = "Plain", "vanilla"
	plain, err := m.Create(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.AddMod(ctx, plain.ID, "P1"); !errors.As(err, &wrong) {
		t.Errorf("a mod on vanilla gave %v", err)
	}
}

func TestDashboard(t *testing.T) {
	m, d := newTestManager(t)
	ctx := context.Background()
	on, err := m.Create(ctx, newServer())
	if err != nil {
		t.Fatal(err)
	}
	in := newServer()
	in.Name = "Off"
	if _, err := m.Create(ctx, in); err != nil {
		t.Fatal(err)
	}
	d.set(on.Container, docker.Container{State: "running", Health: "healthy"})
	if err := m.store.CreateBackup(ctx, store.Backup{ID: uuid.NewString(), ServerID: on.ID, Version: "1", SizeBytes: 7}); err != nil {
		t.Fatal(err)
	}
	got, err := m.Dashboard(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Usage) != 1 || got.Usage[on.ID].CPU != 12.5 {
		t.Errorf("usage = %+v, want only the server that is on", got.Usage)
	}
	if len(got.Backups) != 1 || got.Backups[0].ServerName != on.Name || got.Backups[0].SizeBytes != 7 {
		t.Errorf("backups = %+v", got.Backups)
	}
	if got.Host.DiskTotal <= 0 || got.Host.DiskUsed > got.Host.DiskTotal {
		t.Errorf("host = %+v", got.Host)
	}
}

func TestReadMeminfo(t *testing.T) {
	total, used := readMeminfo(strings.NewReader("MemTotal:  1000 kB\nMemFree:  100 kB\nMemAvailable:  600 kB\n"))
	if total != 1000*1024 || used != 400*1024 {
		t.Errorf("total %d, used %d", total, used)
	}
}

func TestContainerFollowsTheServersName(t *testing.T) {
	m, d := newTestManager(t)
	ctx := context.Background()
	s, err := m.Create(ctx, newServer())
	if err != nil {
		t.Fatal(err)
	}
	restart := func() {
		t.Helper()
		if err := m.Start(ctx, s.ID); err != nil {
			t.Fatal(err)
		}
		m.tasks.Wait()
	}
	restart()
	name := "Mundo de Ñandú 2"
	if _, err := m.Update(ctx, s.ID, store.ServerPatch{Name: &name}); err != nil {
		t.Fatal(err)
	}
	// Still on, in the container with its old name
	if err := m.Stop(ctx, s.ID); err != nil {
		t.Fatal(err)
	}
	m.tasks.Wait()
	restart()
	want := "respawn-minecraft-mundo-de-and-2-" + s.ID[:4]
	if len(d.containers) != 1 || d.containers[want].State != "running" {
		t.Errorf("containers = %+v, want only %s", d.containers, want)
	}
}
