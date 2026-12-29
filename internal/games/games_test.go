package games

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"maps"
	"net/netip"
	"os"
	"path/filepath"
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
	nobody     bool              // is playing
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
	command := strings.Join(cmd[1:], " ")
	f.commands = append(f.commands, command)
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

// chess is a game made up for these tests: nothing in this package may depend on a real one.
type chess struct{}

func (chess) Traits() Traits {
	return Traits{ID: "chess", Name: "Chess", Operators: true, ByName: true, Options: []Option{{ID: "seed", Name: "Seed", MaxLength: 10}},
		Software: []Software{{ID: "club", Name: "Club", Mods: "sets"}, {ID: "plain", Name: "Plain"}}}
}
func (chess) Versions(context.Context, string) ([]string, error) { return []string{"3", "2", "1"}, nil }
func (chess) Older(a, b string) bool                             { return a < b }
func (chess) SendsName(version string) bool                      { return version == "3" }
func (chess) Container(s store.Server, players []store.Player, _ []store.Mod) Container {
	env := []string{"SEED=" + s.Options["seed"]}
	for _, p := range players {
		env = append(env, "PLAYER="+p.Name)
	}
	return Container{Image: "chess", Env: env, DataDir: "/data", Port: 64, UDP: s.Software == "plain", ExtraMB: 100, Skip: []string{"data/libraries/"}}
}
func (chess) FindPlayer(_ context.Context, name string) (store.Player, error) {
	if strings.ToLower(name) != "ada" {
		return store.Player{}, Invalid("nobody is called %s", name)
	}
	return store.Player{UUID: "853c80ef3c3749fdaa49938b674adae6", Name: "Ada"}, nil
}
func (chess) say(ctx context.Context, sh Shell, words ...string) error {
	_, err := sh.Exec(ctx, append([]string{"tell"}, words...)...)
	return err
}
func (c chess) Allow(ctx context.Context, sh Shell, p store.Player, in bool) error {
	return c.say(ctx, sh, map[bool]string{true: "let in", false: "keep out"}[in], p.Name)
}
func (c chess) SetOp(ctx context.Context, sh Shell, p store.Player, op bool) error {
	return c.say(ctx, sh, map[bool]string{true: "op", false: "deop"}[op], p.Name)
}
func (chess) Online(_ context.Context, sh Shell) (*Online, error) {
	if s, ok := sh.(shell); ok && s.m.docker.(*fakeDocker).nobody {
		return &Online{}, nil
	}
	return &Online{Count: 1, Names: []string{"Ada"}}, nil
}
func (chess) Refuse(name string) error {
	if name == "stop" {
		return Invalid("no")
	}
	return nil
}
func (c chess) Command(ctx context.Context, sh Shell, command string) (string, error) {
	return "done", c.say(ctx, sh, command)
}
func (c chess) Hold(ctx context.Context, sh Shell) (Held, error) {
	return Held{Sizes: map[string]int64{"data/world/db/1": 3}, Folder: "data/world/db/"}, c.say(ctx, sh, "hold")
}
func (c chess) Release(ctx context.Context, sh Shell) error { return c.say(ctx, sh, "release") }

func (chess) SearchMods(context.Context, string, string, string) ([]Found, error) {
	return []Found{{Mod: store.Mod{ProjectID: "P1", Title: "Marble"}}}, nil
}
func (chess) Mod(_ context.Context, id string) (store.Mod, error) {
	if id != "P1" {
		return store.Mod{}, Invalid("there is none")
	}
	return store.Mod{ProjectID: "P1", Slug: "marble", Title: "Marble", OnClient: true}, nil
}
func (chess) ModFits(_ context.Context, _, _, version string) (bool, error) {
	return version == "2", nil
}

func newTestManager(t *testing.T) (*Manager, *fakeDocker) {
	d := newFakeDocker()
	m := NewManager(storetest.Open(t), d, []Game{{ID: "chess", Name: "Chess", Editions: []Edition{chess{}}}}, Config{FirstPort: 25565, LastPort: 25570, MaxMemoryMB: 8192, Network: "test", BackupDir: t.TempDir(), BackupEvery: time.Hour, BackupKeep: 2})
	t.Cleanup(m.Close)
	return m, d
}

func newServer() store.NewServer {
	return store.NewServer{Name: "Survival", Software: "club", Version: "2", MemoryMB: 2048, MaxPlayers: 10}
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
	if err := m.Start(ctx, s.ID, "ana"); err != nil {
		t.Fatal(err)
	}
	if s, _ = m.Get(ctx, s.ID); s.State != "preparing" {
		t.Errorf("while downloading it is %s, want preparing", s.State)
	}
	if err := m.Stop(ctx, s.ID, "ana"); !errors.Is(err, ErrBusy) {
		t.Errorf("stopping while it prepares gave %v, want ErrBusy", err)
	}
	close(d.hold)
	m.tasks.Wait()
	if s, _ = m.Get(ctx, s.ID); s.State != "running" {
		t.Errorf("after starting it is %s", s.State)
	}
	spec := d.specs["respawn-chess-survival-"+s.ID[:4]]
	if spec.MemoryMB != 2048+100 || spec.HostPort != 25565 || spec.Port != 64 || spec.Protocol != "tcp" {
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

func TestStopWaitsForTheStart(t *testing.T) {
	m, d := newTestManager(t)
	ctx := context.Background()
	s := startedServer(t, m)
	s, _ = m.Get(ctx, s.ID)
	d.set(s.Container, docker.Container{State: "running", Health: "starting"})
	if err := m.Stop(ctx, s.ID, "ana"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	if c, _ := d.Inspect(ctx, s.Container); c.State != "running" {
		t.Errorf("stopped while it was starting: %s", c.State)
	}
	d.set(s.Container, docker.Container{State: "running", Health: "healthy"})
	m.tasks.Wait()
	if got, _ := m.Get(ctx, s.ID); got.State != "stopped" {
		t.Errorf("once ready it is %s", got.State)
	}
	// One that keeps crashing never gets ready
	d.set(s.Container, docker.Container{State: "running", Health: "starting", Restarts: 2})
	began := time.Now()
	if err := m.Stop(ctx, s.ID, "ana"); err != nil {
		t.Fatal(err)
	}
	m.tasks.Wait()
	if took := time.Since(began); took > 900*time.Millisecond {
		t.Errorf("a crashing server took %s to stop", took)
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
	if err := m.Start(ctx, s.ID, "ana"); err != nil {
		t.Fatal(err)
	}
	m.tasks.Wait()
	if s, _ = m.Get(ctx, s.ID); s.State != "stopped" || !strings.Contains(s.Problem, "already allocated") {
		t.Errorf("state %s, problem %q", s.State, s.Problem)
	}

	d.set(containerName("chess", s.Server), docker.Container{State: "restarting", ExitCode: 137})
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
		"version":  func(s *store.NewServer) { s.Version = "2-beta" },
		"software": func(s *store.NewServer) { s.Software = "bukkit" },
		"option":   func(s *store.NewServer) { s.Options = map[string]string{"cheats": "on"} },
		"seed":     func(s *store.NewServer) { s.Options = map[string]string{"seed": "x\ny"} },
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
	older, newer := "1", "3"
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
	if err := m.Start(ctx, s.ID, "ana"); err != nil {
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
	want := []string{"let in Ada", "op Ada", "deop Ada", "keep out Ada"}
	if !slices.Equal(d.commands, want) {
		t.Errorf("the game was told %q, want %q", d.commands, want)
	}
	if got, _ := m.Get(ctx, s.ID); got.Online == nil || got.Online.Count != 1 || got.Online.Names[0] != "Ada" {
		t.Errorf("online = %+v", got.Online)
	}
}

func TestChoicesReachTheContainer(t *testing.T) {
	m, d := newTestManager(t)
	ctx := context.Background()
	in := newServer()
	in.Software, in.Options = "plain", map[string]string{"seed": " -42 "}
	s, err := m.Create(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.AddPlayer(ctx, s.ID, "ada"); err != nil {
		t.Fatal(err)
	}
	if err := m.Start(ctx, s.ID, "ana"); err != nil {
		t.Fatal(err)
	}
	m.tasks.Wait()
	spec := d.specs[containerName("chess", s.Server)]
	if !slices.Equal(spec.Env, []string{"SEED=-42", "PLAYER=Ada"}) || spec.Protocol != "udp" {
		t.Errorf("container = %+v", spec)
	}
}

func TestAddresses(t *testing.T) {
	m, _ := newTestManager(t)
	m.cfg.Domain, m.cfg.JoinPort, m.cfg.JoinSRV, m.cfg.RoutesFile = "play.example.com", 9000, true, filepath.Join(t.TempDir(), "sub", "routes.json")
	m.cfg.Bind = netip.MustParseAddr("0.0.0.0")
	ctx := context.Background()
	routes := func() string {
		b, err := os.ReadFile(m.cfg.RoutesFile)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(strings.Fields(string(b)), "")
	}
	in := newServer()
	in.Name = "My World"
	s, err := m.Create(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if s.Join != "my-world.play.example.com:9000" {
		t.Errorf("join = %s: this version needs the port", s.Join)
	}
	if want := `{"my-world.play.example.com":{"name":"MyWorld","address":"127.0.0.1:25565","wake":true}}`; routes() != want {
		t.Errorf("routes = %s", routes())
	}
	in.Name = "my-world"
	var wrong *InvalidError
	if _, err := m.Create(ctx, in); !errors.As(err, &wrong) {
		t.Errorf("a second server with the same address gave %v", err)
	}
	name, newer := "Other", "3"
	if s, err = m.Update(ctx, s.ID, store.ServerPatch{Name: &name, Version: &newer}); err != nil || s.Join != "other.play.example.com" {
		t.Errorf("after renaming: %q, %v", s.Join, err)
	}
	mine := "mc.example.org"
	if s, _ = m.Update(ctx, s.ID, store.ServerPatch{Address: &mine}); s.Join != mine {
		t.Errorf("join = %s, want the address someone wrote", s.Join)
	}
	if err := m.Delete(ctx, s.ID); err != nil {
		t.Fatal(err)
	}
	m.tasks.Wait()
	if routes() != "{}" {
		t.Errorf("after deleting it, routes = %s", routes())
	}
}

func TestCommandsLeftToThePanel(t *testing.T) {
	m, d := newTestManager(t)
	ctx := context.Background()
	s := startedServer(t, m)
	for _, c := range []string{"stop", "/STOP", "say hi\nstop", ""} {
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
	d.files = tarOf(t, map[string]string{"data/world/level.dat": "the old world", "data/libraries/x.jar": "big", "data/world/db/1": "abcdef", "data/world/db/2": "new"})

	if err := m.CreateBackup(ctx, s.ID); err != nil {
		t.Fatal(err)
	}
	m.tasks.Wait()
	if want := []string{"hold", "release"}; !slices.Equal(d.commands, want) {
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
	got2 := map[string]string{}
	r := tar.NewReader(bytes.NewReader(d.imported[containerName("chess", s.Server)]))
	for {
		h, err := r.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(r)
		got2[h.Name] = string(b)
	}
	// Without what is downloaded again, and only what the game said was safe of its database
	if want := map[string]string{"data/world/level.dat": "the old world", "data/world/db/1": "abc"}; !maps.Equal(got2, want) {
		t.Errorf("restored %v, want %v", got2, want)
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
	if found, err := m.SearchMods(ctx, s.ID, "lith"); err != nil || len(found) != 1 || found[0].Title != "Marble" {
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
	newer := "3"
	if _, err := m.Update(ctx, s.ID, store.ServerPatch{Version: &newer}); err == nil || !strings.Contains(err.Error(), "Marble") {
		t.Errorf("a version the mod does not have gave %v", err)
	}
	if err := m.RemoveMod(ctx, s.ID, "P1"); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Update(ctx, s.ID, store.ServerPatch{Version: &newer}); err != nil {
		t.Errorf("without the mod: %v", err)
	}

	in := newServer()
	in.Name, in.Software = "Plain", "plain"
	plain, err := m.Create(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.AddMod(ctx, plain.ID, "P1"); !errors.As(err, &wrong) {
		t.Errorf("a mod where there are none gave %v", err)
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
		if err := m.Start(ctx, s.ID, "ana"); err != nil {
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
	if err := m.Stop(ctx, s.ID, "ana"); err != nil {
		t.Fatal(err)
	}
	m.tasks.Wait()
	restart()
	want := "respawn-chess-mundo-de-and-2-" + s.ID[:4]
	if len(d.containers) != 1 || d.containers[want].State != "running" {
		t.Errorf("containers = %+v, want only %s", d.containers, want)
	}
}
