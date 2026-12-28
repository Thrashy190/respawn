package games

import (
	"context"
	"fmt"
	"io"
	"strings"
	"unicode"

	"github.com/Thrashy190/respawn/internal/docker"
	"github.com/Thrashy190/respawn/internal/store"
)

// Game is something people play. Each one is a package of its own under internal/games, and cmd/respawn lists them:
// nothing here knows any of them by name.
type Game struct {
	// ID is part of the containers' names: lower case and without spaces.
	ID    string
	Name  string
	Terms Terms
	// Editions are the ways to run it that work differently. Most games have one.
	Editions []Edition
}

// Terms is what one has to accept to run the game.
type Terms struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// Traits is what the panel needs to know about an edition.
type Traits struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// About says who can play on it.
	About    string     `json:"about"`
	Software []Software `json:"software"` // the first one is what the panel suggests
	Options  []Option   `json:"options"`
	// Account is what a player needs to have.
	Account string `json:"account"`
	// Operators means players can be given the game's own admin commands.
	Operators bool `json:"operators"`
	// ByName means players' games say which address they typed, so many servers can share one port (respawn router).
	ByName bool `json:"byName"`
}

// Software is a program that runs the game. Its ID is unique among every game.
type Software struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	About string `json:"about"`
	// Mods is what it calls its add-ons, such as "plugins", or "" when it takes none.
	Mods string `json:"mods"`
}

// Option is a text one can choose when making the server, and not later.
type Option struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Hint      string `json:"hint"`
	MaxLength int    `json:"maxLength"`
}

// Container is what an edition decides about its container. The manager decides the rest: names, limits, networks.
type Container struct {
	Image      string
	Entrypoint []string // nil: the image's own
	Env        []string
	// DataDir is the folder with the world, kept in a volume.
	DataDir string
	Port    int
	UDP     bool
	// ExtraMB is the memory the container needs besides what the server was given.
	ExtraMB int
	// Skip are the paths left out of backups because the server gets them again when it starts.
	Skip []string
}

// Shell reaches a server that is on. Its methods return ErrNotRunning when it is not.
type Shell interface {
	// Exec runs a program inside the container.
	Exec(ctx context.Context, cmd ...string) (string, error)
	// Follow writes the log from now on, until ctx ends.
	Follow(ctx context.Context, w io.Writer) error
}

// Held is what can be copied of a world while people play. The zero value is everything.
type Held struct {
	// Sizes says how much of a file counts: the game may have written more after it.
	Sizes map[string]int64
	// Folder is where a file that is not in Sizes does not count at all.
	Folder string
}

// Edition runs one kind of server. To add a game, write one of these; if it takes mods, write a Modder too.
type Edition interface {
	Traits() Traits
	// Versions are the ones that can be chosen, newest first.
	Versions(ctx context.Context, software string) ([]string, error)
	// Older says whether a world of version b would be going back with version a.
	Older(a, b string) bool
	Container(s store.Server, players []store.Player, mods []store.Mod) Container
	// SendsName says whether that version tells the address someone typed even when DNS sent it elsewhere (SRV).
	SendsName(version string) bool

	// FindPlayer turns what someone wrote into a player the server will recognise.
	FindPlayer(ctx context.Context, name string) (store.Player, error)
	// Allow lets a player in, or keeps them out, while the server is on.
	Allow(ctx context.Context, sh Shell, p store.Player, in bool) error
	SetOp(ctx context.Context, sh Shell, p store.Player, op bool) error
	Online(ctx context.Context, sh Shell) (*Online, error)

	// Refuse says why a console command cannot be used, or nil. name is its first word, in lower case.
	Refuse(name string) error
	Command(ctx context.Context, sh Shell, command string) (string, error)

	// Hold writes the world down and keeps the game from changing it until Release, which must be harmless when
	// nothing was held.
	Hold(ctx context.Context, sh Shell) (Held, error)
	Release(ctx context.Context, sh Shell) error
}

// Modder is an Edition with software that takes mods.
type Modder interface {
	SearchMods(ctx context.Context, software, version, query string) ([]Found, error)
	Mod(ctx context.Context, projectID string) (store.Mod, error)
	ModFits(ctx context.Context, projectID, software, version string) (bool, error)
}

// Info is a game as the panel gets it.
type Info struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Terms    Terms    `json:"terms"`
	Editions []Traits `json:"editions"`
}

// Games lists what servers can be made of.
func (m *Manager) Games() []Info {
	out := make([]Info, len(m.games))
	for i, g := range m.games {
		out[i] = Info{ID: g.ID, Name: g.Name, Terms: g.Terms}
		for _, e := range g.Editions {
			out[i].Editions = append(out[i].Editions, e.Traits())
		}
	}
	return out
}

// kind is a software with the game and the edition it belongs to.
type kind struct {
	game    Game
	edition Edition
	Software
}

func kindsOf(games []Game) map[string]kind {
	out := map[string]kind{}
	for _, g := range games {
		for _, e := range g.Editions {
			for _, s := range e.Traits().Software {
				if _, taken := out[s.ID]; taken {
					panic("two games have software called " + s.ID)
				}
				out[s.ID] = kind{g, e, s}
			}
		}
	}
	return out
}

func (m *Manager) kind(software string) (kind, error) {
	k, ok := m.kinds[software]
	if !ok {
		return k, Invalid("this Respawn has no software called %q", software)
	}
	return k, nil
}

// Terms are the ones to accept before making a server with that software.
func (m *Manager) Terms(software string) (Terms, error) {
	k, err := m.kind(software)
	return k.game.Terms, err
}

// checkOptions keeps the options that were filled in, and refuses the ones that could break the server's files.
func checkOptions(allowed []Option, given map[string]string) (map[string]string, error) {
	out := map[string]string{}
	for id, value := range given {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		var o Option
		for _, a := range allowed {
			if a.ID == id {
				o = a
			}
		}
		if o.ID == "" {
			return nil, Invalid("this kind of server has no option %q", id)
		}
		if len([]rune(value)) > o.MaxLength {
			return nil, Invalid("%s can have up to %d characters", strings.ToLower(o.Name), o.MaxLength)
		}
		if strings.ContainsFunc(value, func(r rune) bool { return !unicode.IsPrint(r) || r == '\\' }) {
			return nil, Invalid("%s has a character that cannot be used", strings.ToLower(o.Name))
		}
		out[id] = value
	}
	return out, nil
}

// shell reaches a server by its id: its container can change name between two calls.
type shell struct {
	m  *Manager
	id string
}

func (s shell) Exec(ctx context.Context, cmd ...string) (string, error) {
	srv, err := s.m.store.Server(ctx, s.id)
	if err != nil {
		return "", err
	}
	out, err := s.m.docker.Exec(ctx, srv.Container, cmd...)
	return out, notRunning(err)
}

func (s shell) Follow(ctx context.Context, w io.Writer) error {
	srv, err := s.m.store.Server(ctx, s.id)
	if err != nil {
		return err
	}
	return notRunning(s.m.docker.Logs(ctx, srv.Container, 0, w))
}

// spec turns what the edition decides into a whole container.
func (m *Manager) containerSpec(k kind, s store.Server, players []store.Player, mods []store.Mod) docker.Spec {
	c := k.edition.Container(s, players, mods)
	spec := docker.Spec{
		Name: s.Container, ServerID: s.ID, Image: c.Image, Entrypoint: c.Entrypoint, Env: c.Env,
		Network: m.cfg.Network, Volume: s.Volume, Mount: c.DataDir,
		HostIP: m.cfg.Bind, HostPort: s.Port, Port: c.Port, Protocol: "tcp",
		MemoryMB: s.MemoryMB + c.ExtraMB,
	}
	if c.UDP {
		spec.Protocol = "udp"
	}
	return spec
}

// Invalid is a mistake in what was asked, in words for the person who asked.
func Invalid(format string, args ...any) error { return &InvalidError{fmt.Sprintf(format, args...)} }
