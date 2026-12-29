// Package games runs game servers: it turns what the database says about each into a container.
package games

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/netip"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Thrashy190/respawn/internal/docker"
	"github.com/Thrashy190/respawn/internal/events"
	"github.com/Thrashy190/respawn/internal/store"
)

// ErrBusy means something else is being done to the server.
var ErrBusy = errors.New("the server is busy: wait for it to finish")

// InvalidError is a mistake in what was asked, in words for the person who asked.
type InvalidError struct{ msg string }

func (e *InvalidError) Error() string { return e.msg }

// Docker is what the manager needs from Docker (internal/docker). Tests use a fake one.
type Docker interface {
	EnsureImage(ctx context.Context, ref string) error
	EnsureNetwork(ctx context.Context, name string) error
	CreateVolume(ctx context.Context, name, serverID string) error
	RemoveVolume(ctx context.Context, name string) error
	Create(ctx context.Context, s docker.Spec) error
	Start(ctx context.Context, name string) error
	Stop(ctx context.Context, name string, wait time.Duration) error
	Remove(ctx context.Context, name string) error
	Inspect(ctx context.Context, name string) (docker.Container, error)
	Usage(ctx context.Context, name string) (docker.Usage, error)
	Exec(ctx context.Context, name string, cmd ...string) (string, error)
	Logs(ctx context.Context, name string, tail int, w io.Writer) error
	Export(ctx context.Context, name, path string) (io.ReadCloser, error)
	Import(ctx context.Context, name, path string, tar io.Reader) error
}

// Store is what the manager needs from the database.
type Store interface {
	Servers(ctx context.Context) ([]store.Server, error)
	Server(ctx context.Context, id string) (store.Server, error)
	CreateServer(ctx context.Context, in store.NewServer, firstPort, lastPort int) (store.Server, error)
	UpdateServer(ctx context.Context, id string, p store.ServerPatch) (store.Server, error)
	SetContainer(ctx context.Context, id, container string) error
	DeleteServer(ctx context.Context, id string) error

	Players(ctx context.Context, serverID string) ([]store.Player, error)
	SetPlayer(ctx context.Context, serverID string, p store.Player) error
	DeletePlayer(ctx context.Context, serverID, uuid string) (store.Player, error)

	Mods(ctx context.Context, serverID string) ([]store.Mod, error)
	AddMod(ctx context.Context, serverID string, mod store.Mod) error
	DeleteMod(ctx context.Context, serverID, projectID string) error

	Backups(ctx context.Context, serverID string) ([]store.Backup, error)
	RecentBackups(ctx context.Context, limit int) ([]store.RecentBackup, error)
	Backup(ctx context.Context, serverID, id string) (store.Backup, error)
	CreateBackup(ctx context.Context, b store.Backup) error
	DeleteBackup(ctx context.Context, serverID, id string) error
	Restored(ctx context.Context, serverID, volume, version string) (store.Server, error)
}

// Config is what the settings say about running servers.
type Config struct {
	// Bind is the address of this machine where the servers' ports answer.
	Bind netip.Addr
	// FirstPort and LastPort are the ports servers may use.
	FirstPort, LastPort int
	// MaxMemoryMB is the most one server may ask for.
	MaxMemoryMB int
	// Network is the Docker network the servers are on, apart from everything else.
	Network string
	// Domain is under which each server gets an address of its own, or "" for none. JoinPort is the port players have
	// to write, or 0 when it is the game's usual one; with JoinSRV, a DNS record already tells it to the games that
	// can use one. RoutesFile is where the router reads which address is whose.
	Domain     string
	JoinPort   int
	JoinSRV    bool
	RoutesFile string
	// BackupDir is where the backups are written.
	BackupDir string
	// BackupEvery is how often a running server gets one by itself (0: never), and BackupKeep how many of those stay.
	BackupEvery time.Duration
	BackupKeep  int
	// Tell sends what happens to another system (news.go), or is nil.
	Tell func(events.Event)
}

// stopWait is how long a server has to save its world before it is killed.
const stopWait = 90 * time.Second

// Manager runs the servers. What takes long (downloading an image, stopping) happens in the background: the request
// that asked for it returns at once and State tells how it goes.
type Manager struct {
	store  Store
	docker Docker
	games  []Game
	kinds  map[string]kind // by software
	cfg    Config
	routes sync.Mutex // held while the routes are written

	ctx     context.Context // ends when Respawn stops
	cancel  context.CancelFunc
	watch   context.Context // ends when consoles must close
	unwatch context.CancelFunc
	tasks   sync.WaitGroup

	mu     sync.Mutex
	doing  map[string]string // server id → what is being done to it
	failed map[string]string // server id → why the last thing did not work
	online map[string]online // server id → who was playing a moment ago
}

func NewManager(st Store, d Docker, games []Game, cfg Config) *Manager {
	ctx, cancel := context.WithCancel(context.Background())
	watch, unwatch := context.WithCancel(context.Background())
	return &Manager{
		store: st, docker: d, games: games, kinds: kindsOf(games), cfg: cfg, ctx: ctx, cancel: cancel, watch: watch, unwatch: unwatch,
		doing: map[string]string{}, failed: map[string]string{}, online: map[string]online{},
	}
}

// Close gives what is under way a few seconds to end, then interrupts it. The game servers keep running.
func (m *Manager) Close() {
	done := make(chan struct{})
	go func() { m.tasks.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
	}
	m.cancel()
	<-done
}

// begin takes the server for one task. Every change to a container goes through here, so two never overlap.
func (m *Manager) begin(id, what string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.doing[id] != "" {
		return ErrBusy
	}
	m.doing[id] = what
	delete(m.failed, id)
	return nil
}

func (m *Manager) end(id string, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err != nil {
		m.failed[id] = err.Error()
	}
	delete(m.doing, id)
}

// background runs fn as the server's only task and returns without waiting for it.
func (m *Manager) background(id, what string, fn func(ctx context.Context) error) error {
	if err := m.begin(id, what); err != nil {
		return err
	}
	m.tasks.Go(func() {
		err := fn(m.ctx)
		if err != nil {
			slog.Error("game server", "id", id, "doing", what, "err", err)
			m.tellFailed(id, what, err)
		}
		m.end(id, err)
	})
	return nil
}

// Status is a server and how it is right now.
type Status struct {
	store.Server
	// State is stopped, starting, running, unhealthy or crashing, or the task under way: preparing, stopping,
	// deleting…
	State string `json:"state"`
	// Problem says what went wrong, or is empty.
	Problem string `json:"problem"`
	// Online is who is playing, or null when that is not known.
	Online *Online `json:"online"`
	// Join is what players type to get in, or "" when Respawn does not know.
	Join string `json:"join"`
	// LimitMB is the most memory its container can use, a little over what the game gets.
	LimitMB int `json:"limitMb"`
}

// status asks Docker, which is the only one that knows: a server can also stop by itself or with the machine.
func (m *Manager) status(ctx context.Context, s store.Server) Status {
	out := Status{Server: s, State: "stopped"}
	k, err := m.kind(s.Software)
	if err != nil {
		out.State, out.Problem = "unknown", "This version of Respawn does not have its game"
		return out
	}
	out.Join, out.LimitMB = m.join(k, s), s.MemoryMB+k.edition.Container(s, nil, nil).ExtraMB
	c, err := m.docker.Inspect(ctx, s.Container)
	switch {
	case errors.Is(err, docker.ErrNoContainer):
	case err != nil:
		slog.Error("inspect a server", "id", s.ID, "err", err)
		out.State, out.Problem = "unknown", "Docker does not answer"
	case c.State == "restarting" || c.State == "running" && c.Restarts > 0 && c.Health != "healthy":
		out.State, out.Problem = "crashing", "It closes while starting. The console says why."
		if c.OOMKilled || c.ExitCode == 137 {
			out.Problem = "It ran out of memory. Give it more in its settings."
		}
	case c.State == "running" && c.Health == "healthy":
		out.State = "running"
	case c.State == "running" && c.Health == "unhealthy":
		out.State, out.Problem = "unhealthy", "It is on but does not answer players."
	case c.State == "running":
		out.State = "starting"
	}

	if out.State == "running" {
		out.Online = m.whoIsOnline(ctx, k, s.ID)
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if what := m.doing[s.ID]; what != "" {
		out.State, out.Problem = what, ""
	} else if why := m.failed[s.ID]; why != "" {
		out.Problem = why
	}
	return out
}

func (m *Manager) List(ctx context.Context) ([]Status, error) {
	servers, err := m.store.Servers(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Status, len(servers))
	var wg sync.WaitGroup
	for i, s := range servers {
		wg.Go(func() { out[i] = m.status(ctx, s) })
	}
	wg.Wait()
	return out, nil
}

func (m *Manager) Get(ctx context.Context, id string) (Status, error) {
	s, err := m.store.Server(ctx, id)
	if err != nil {
		return Status{}, err
	}
	return m.status(ctx, s), nil
}

func (m *Manager) Versions(ctx context.Context, software string) ([]string, error) {
	k, err := m.kind(software)
	if err != nil {
		return nil, err
	}
	return k.edition.Versions(ctx, software)
}

var notInNames = regexp.MustCompile(`[^a-z0-9]+`)

// slug is a name as it goes in addresses and containers: "My world!" is my-world. It can be empty.
func slug(name string) string {
	return strings.Trim(notInNames.ReplaceAllString(strings.ToLower(name), "-"), "-")
}

// containerName is what the server's container is called in Docker's lists: respawn-minecraft-survival-7b5a. The start
// of the id keeps apart two servers whose names read the same there, even of two Respawns on one Docker.
func containerName(game string, s store.Server) string {
	parts := []string{"respawn", game, slug(s.Name), s.ID[:4]}
	return strings.Join(slices.DeleteFunc(parts, func(p string) bool { return p == "" }), "-")
}

var nameRule = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} ._-]{0,39}$`)

func (m *Manager) check(name string, memoryMB, maxPlayers int) error {
	switch {
	case !nameRule.MatchString(name):
		return Invalid("the name can have up to 40 letters, numbers, spaces, dots and dashes")
	case memoryMB < 1024 || memoryMB > m.cfg.MaxMemoryMB:
		return Invalid("memory goes from 1024 to %d MB", m.cfg.MaxMemoryMB)
	case maxPlayers < 1 || maxPlayers > 1000:
		return Invalid("players go from 1 to 1000")
	}
	return nil
}

func (m *Manager) checkVersion(ctx context.Context, software, version string) error {
	versions, err := m.Versions(ctx, software)
	if err != nil {
		return err
	}
	if !slices.Contains(versions, version) {
		return Invalid("%s has no version %s", software, version)
	}
	return nil
}

// Create saves a server. Nothing runs until Start.
func (m *Manager) Create(ctx context.Context, in store.NewServer) (Status, error) {
	in.Name = strings.TrimSpace(in.Name)
	if err := m.check(in.Name, in.MemoryMB, in.MaxPlayers); err != nil {
		return Status{}, err
	}
	if err := m.checkVersion(ctx, in.Software, in.Version); err != nil {
		return Status{}, err
	}
	k, err := m.kind(in.Software)
	if err != nil {
		return Status{}, err
	}
	if in.Options, err = checkOptions(k.edition.Traits().Options, in.Options); err != nil {
		return Status{}, err
	}
	if err := m.checkLabel(ctx, k, store.Server{Name: in.Name}); err != nil {
		return Status{}, err
	}
	s, err := m.store.CreateServer(ctx, in, m.cfg.FirstPort, m.cfg.LastPort)
	if err != nil {
		return Status{}, err
	}
	m.publishRoutes(ctx)
	return m.status(ctx, s), nil
}

// Update changes the settings. They take effect the next time the server starts.
func (m *Manager) Update(ctx context.Context, id string, p store.ServerPatch) (Status, error) {
	s, err := m.store.Server(ctx, id)
	if err != nil {
		return Status{}, err
	}
	k, err := m.kind(s.Software)
	if err != nil {
		return Status{}, err
	}
	name, memory, players := s.Name, s.MemoryMB, s.MaxPlayers
	if p.Name != nil {
		*p.Name = strings.TrimSpace(*p.Name)
		name = *p.Name
	}
	if p.MemoryMB != nil {
		memory = *p.MemoryMB
	}
	if p.MaxPlayers != nil {
		players = *p.MaxPlayers
	}
	if err := m.check(name, memory, players); err != nil {
		return Status{}, err
	}
	if name != s.Name {
		if err := m.checkLabel(ctx, k, store.Server{ID: s.ID, Name: name}); err != nil {
			return Status{}, err
		}
	}
	if p.IdleMinutes != nil && (*p.IdleMinutes < 0 || *p.IdleMinutes > 1440) {
		return Status{}, Invalid("the minutes with nobody playing go from 1 to 1440, or 0 to leave it on")
	}
	if p.Address != nil {
		*p.Address = strings.TrimSpace(*p.Address)
		if len(*p.Address) > 253 || strings.ContainsAny(*p.Address, " \t\n/") {
			return Status{}, Invalid("the address is a name or an IP, with its port if it has one")
		}
	}
	if p.Version != nil && *p.Version != s.Version {
		if k.edition.Older(*p.Version, s.Version) {
			return Status{}, Invalid("going back from %s to %s would break the world: restore a backup instead", s.Version, *p.Version)
		}
		if err := m.checkVersion(ctx, s.Software, *p.Version); err != nil {
			return Status{}, err
		}
		if err := m.checkMods(ctx, s, *p.Version); err != nil {
			return Status{}, err
		}
	}
	if s, err = m.store.UpdateServer(ctx, id, p); err != nil {
		return Status{}, err
	}
	m.publishRoutes(ctx)
	return m.status(ctx, s), nil
}

// Start makes the server's container again, with its settings of now, and starts it. by is who asked, for the news.
func (m *Manager) Start(ctx context.Context, id, by string) error {
	if _, err := m.store.Server(ctx, id); err != nil {
		return err
	}
	return m.background(id, "preparing", func(ctx context.Context) error {
		// Read here and not before, so that the last change to the settings counts
		s, err := m.store.Server(ctx, id)
		if err != nil {
			return err
		}
		c, err := m.docker.Inspect(ctx, s.Container)
		if err != nil && !errors.Is(err, docker.ErrNoContainer) {
			return err
		}
		if c.State == "running" {
			return nil
		}
		if err := m.run(ctx, s); err != nil {
			return err
		}
		m.tellDone("started", s, by)
		return nil
	})
}

// spec describes the server's container with everything the database says about it.
func (m *Manager) spec(ctx context.Context, s store.Server) (docker.Spec, error) {
	k, err := m.kind(s.Software)
	if err != nil {
		return docker.Spec{}, err
	}
	players, err := m.store.Players(ctx, s.ID)
	if err != nil {
		return docker.Spec{}, err
	}
	mods, err := m.store.Mods(ctx, s.ID)
	if err != nil {
		return docker.Spec{}, err
	}
	return m.containerSpec(k, s, players, mods), nil
}

// run is the body of Start, for tasks that already hold the server.
func (m *Manager) run(ctx context.Context, s store.Server) error {
	k, err := m.kind(s.Software)
	if err != nil {
		return err
	}
	if name := containerName(k.game.ID, s); name != s.Container {
		// The server was renamed. The old container goes first: once its name is forgotten nobody would remove it
		if err := m.docker.Remove(ctx, s.Container); err != nil {
			return fmt.Errorf("remove the old container: %w", err)
		}
		if err := m.store.SetContainer(ctx, s.ID, name); err != nil {
			return err
		}
		s.Container = name
	}
	spec, err := m.spec(ctx, s)
	if err != nil {
		return err
	}
	if err := m.docker.EnsureImage(ctx, spec.Image); err != nil {
		return fmt.Errorf("download %s: %w", spec.Image, err)
	}
	if err := m.docker.EnsureNetwork(ctx, spec.Network); err != nil {
		return fmt.Errorf("make the network: %w", err)
	}
	if err := m.docker.CreateVolume(ctx, s.Volume, s.ID); err != nil {
		return fmt.Errorf("make the volume: %w", err)
	}
	if err := m.docker.Remove(ctx, spec.Name); err != nil {
		return fmt.Errorf("remove the old container: %w", err)
	}
	if err := m.docker.Create(ctx, spec); err != nil {
		return fmt.Errorf("make the container: %w", err)
	}
	if err := m.docker.Start(ctx, spec.Name); err != nil {
		return fmt.Errorf("start: %w", err)
	}
	return nil
}

// Stop lets the server save its world and end. by is who asked, for the news.
func (m *Manager) Stop(ctx context.Context, id, by string) error {
	if _, err := m.store.Server(ctx, id); err != nil {
		return err
	}
	return m.background(id, "stopping", func(ctx context.Context) error {
		s, err := m.store.Server(ctx, id)
		if err != nil {
			return err
		}
		if err := m.halt(ctx, s.Container); err != nil {
			return err
		}
		m.tellDone("stopped", s, by)
		return nil
	})
}

// halt lets the game save its world and ends its container. One that is still starting may not listen to the signal
// yet, and Docker would then wait for all of stopWait and kill it with its world open: it gets to finish first.
func (m *Manager) halt(ctx context.Context, container string) error {
	for limit := time.Now().Add(stopWait); time.Now().Before(limit); {
		c, err := m.docker.Inspect(ctx, container)
		if err != nil || c.State != "running" || c.Health != "starting" || c.Restarts > 0 {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
	return m.docker.Stop(ctx, container, stopWait)
}

// Delete removes a server with its world and its backups.
func (m *Manager) Delete(ctx context.Context, id string) error {
	if _, err := m.store.Server(ctx, id); err != nil {
		return err
	}
	return m.background(id, "deleting", func(ctx context.Context) error {
		s, err := m.store.Server(ctx, id)
		if err != nil {
			return err
		}
		if err := m.docker.Remove(ctx, s.Container); err != nil {
			return err
		}
		if err := m.docker.RemoveVolume(ctx, s.Volume); err != nil {
			return err
		}
		if err := os.RemoveAll(m.backupDir(id)); err != nil {
			return err
		}
		if err := m.store.DeleteServer(ctx, id); err != nil {
			return err
		}
		m.publishRoutes(ctx)
		return nil
	})
}
