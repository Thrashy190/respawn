package minecraft

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Thrashy190/respawn/internal/games"
	"github.com/Thrashy190/respawn/internal/store"
)

// oldest is the first version offered: older ones need a Java that no longer gets fixes.
const oldest = "1.17"

// Java is Minecraft Java Edition, in itzg/minecraft-server. The addresses are where each project says what it has.
type Java struct {
	Mojang, Paper, Fabric string
	// Profiles finds a player by name.
	Profiles string
	// Modrinth has the mods and plugins.
	Modrinth string

	versions memory
}

func NewJava() *Java {
	return &Java{
		Mojang:   "https://piston-meta.mojang.com/mc/game/version_manifest_v2.json",
		Paper:    "https://fill.papermc.io/v3/projects/paper",
		Fabric:   "https://meta.fabricmc.net/v2/versions/game",
		Profiles: "https://api.mojang.com/users/profiles/minecraft/",
		Modrinth: "https://api.modrinth.com/v2",
	}
}

func (*Java) Traits() games.Traits {
	return games.Traits{
		ID: "java", Name: "Java", About: "For people on a computer with Minecraft Java.",
		Account: "Minecraft Java account", Operators: true, ByName: true,
		Options: []games.Option{seed},
		Software: []games.Software{
			{ID: "paper", Name: "Paper", About: "Fast, and takes plugins. Players join with their normal game.", Mods: "plugins"},
			{ID: "fabric", Name: "Fabric", About: "Takes mods. Many need to be in each player's game too.", Mods: "mods"},
			{ID: "vanilla", Name: "Vanilla", About: "The game exactly as Mojang makes it."},
		},
	}
}

func (j *Java) Versions(ctx context.Context, software string) ([]string, error) {
	return j.versions.get(software, func() ([]string, error) {
		var all []string
		var err error
		switch software {
		case "vanilla":
			var res struct {
				Versions []struct{ ID string }
			}
			err = getJSON(ctx, j.Mojang, &res)
			for _, v := range res.Versions {
				all = append(all, v.ID)
			}
		case "paper":
			var res struct{ Versions map[string][]string }
			err = getJSON(ctx, j.Paper, &res)
			for _, group := range res.Versions {
				all = append(all, group...)
			}
		case "fabric":
			var res []struct{ Version string }
			err = getJSON(ctx, j.Fabric, &res)
			for _, v := range res {
				all = append(all, v.Version)
			}
		}
		if err != nil {
			return nil, fmt.Errorf("list the versions of %s: %w", software, err)
		}
		// Snapshots and release candidates have letters, which parseVersion refuses
		return newestFirst(slices.DeleteFunc(all, func(v string) bool {
			_, ok := parseVersion(v)
			return !ok || compareVersions(v, oldest) < 0
		})), nil
	})
}

func (*Java) Older(a, b string) bool { return compareVersions(a, b) < 0 }

// SendsName: before 26.4 the game only told where a DNS record (SRV) had sent it, not what the player typed.
func (*Java) SendsName(version string) bool { return compareVersions(version, "26.4") >= 0 }

// javaFor says which Java a Minecraft version runs on: a newer one breaks old versions, an older one does not start
// the new ones.
func javaFor(version string) string {
	switch {
	case compareVersions(version, "26.0") >= 0:
		return "java25"
	case compareVersions(version, "1.20.5") >= 0:
		return "java21"
	default:
		return "java17"
	}
}

func (*Java) Container(s store.Server, players []store.Player, mods []store.Mod) games.Container {
	var whitelist, ops, projects []string
	for _, p := range players {
		whitelist = append(whitelist, p.UUID)
		if p.Op {
			ops = append(ops, p.UUID)
		}
	}
	for _, mod := range mods {
		// The most stable version there is for this Minecraft: some mods only have betas
		projects = append(projects, mod.ProjectID+":alpha+")
	}
	return games.Container{
		Image: "itzg/minecraft-server:" + javaFor(s.Version),
		Env: []string{
			"EULA=TRUE", // accepted when the server was created
			"TYPE=" + strings.ToUpper(s.Software),
			"VERSION=" + s.Version,
			fmt.Sprintf("MEMORY=%dM", s.MemoryMB),
			fmt.Sprintf("MAX_PLAYERS=%d", s.MaxPlayers),
			"MOTD=" + s.Name,
			"SEED=" + s.Options["seed"],
			// Mojang confirms that each player is who they say; without it a whitelist of names protects nothing
			"ONLINE_MODE=TRUE",
			"ENABLE_WHITELIST=TRUE",
			"ENFORCE_WHITELIST=TRUE",
			// The lists in the panel win over whatever changed in the game
			"WHITELIST=" + strings.Join(whitelist, ","),
			"EXISTING_WHITELIST_FILE=SYNCHRONIZE",
			"OPS=" + strings.Join(ops, ","),
			"EXISTING_OPS_FILE=SYNCHRONIZE",
			// Taking one off the list removes its file
			"MODRINTH_PROJECTS=" + strings.Join(projects, ","),
			"MODRINTH_DOWNLOAD_DEPENDENCIES=required",
		},
		DataDir: dataDir, Port: 25565,
		ExtraMB: 1024, // Java itself, besides the memory of the game
		Skip:    []string{"data/libraries/", "data/versions/", "data/cache/", "data/logs/"},
	}
}

var javaName = regexp.MustCompile(`^[A-Za-z0-9_]{1,16}$`)

// FindPlayer asks Mojang who has that name. The uuid stays the same when they change it.
func (j *Java) FindPlayer(ctx context.Context, name string) (store.Player, error) {
	if !javaName.MatchString(name) {
		return store.Player{}, games.Invalid("a Minecraft name has up to 16 letters, numbers and _")
	}
	var res struct{ ID, Name string }
	err := getJSON(ctx, j.Profiles+name, &res)
	var status *statusError
	if errors.As(err, &status) && (status.code == http.StatusNotFound || status.code == http.StatusNoContent) {
		return store.Player{}, games.Invalid("no Minecraft Java account is called %s", name)
	}
	if err != nil {
		return store.Player{}, fmt.Errorf("ask Mojang about %s: %w", name, err)
	}
	return store.Player{UUID: res.ID, Name: res.Name}, nil
}

// rcon gives the game a command through its remote console, from inside the container: that port is never published.
func rcon(ctx context.Context, sh games.Shell, command ...string) (string, error) {
	return sh.Exec(ctx, append([]string{"rcon-cli", "--"}, command...)...)
}

func (*Java) Command(ctx context.Context, sh games.Shell, command string) (string, error) {
	return rcon(ctx, sh, command)
}

func (*Java) Refuse(name string) error {
	switch name {
	case "stop", "restart":
		// Docker would take it for a crash and start it again
		return games.Invalid("use the panel's buttons to stop the server")
	case "whitelist", "op", "deop":
		return games.Invalid("use the Players tab: it is what counts when the server starts")
	}
	return nil
}

func (*Java) Allow(ctx context.Context, sh games.Shell, p store.Player, in bool) error {
	what := "remove" // it also throws them out, because of ENFORCE_WHITELIST
	if in {
		what = "add"
	}
	_, err := rcon(ctx, sh, "whitelist", what, p.Name)
	return err
}

func (*Java) SetOp(ctx context.Context, sh games.Shell, p store.Player, op bool) error {
	what := "deop"
	if op {
		what = "op"
	}
	_, err := rcon(ctx, sh, what, p.Name)
	return err
}

// The game says "There are 2 of a max of 10 players online: Ada, Grace".
var javaList = regexp.MustCompile(`There are (\d+) of a max(?: of)? \d+ players online:?\s*(.*)`)

func (*Java) Online(ctx context.Context, sh games.Shell) (*games.Online, error) {
	answer, err := rcon(ctx, sh, "list")
	if err != nil {
		return nil, err
	}
	found := javaList.FindStringSubmatch(games.Plain(answer))
	if found == nil {
		return nil, nil
	}
	n, _ := strconv.Atoi(found[1])
	out := &games.Online{Count: n, Names: []string{}}
	for name := range strings.SplitSeq(found[2], ",") {
		if name = strings.TrimSpace(name); name != "" {
			out.Names = append(out.Names, name)
		}
	}
	return out, nil
}

func (*Java) Hold(ctx context.Context, sh games.Shell) (games.Held, error) {
	if _, err := rcon(ctx, sh, "save-off"); err != nil {
		return games.Held{}, err
	}
	_, err := rcon(ctx, sh, "save-all", "flush")
	return games.Held{}, err
}

func (*Java) Release(ctx context.Context, sh games.Shell) error {
	_, err := rcon(ctx, sh, "save-on")
	return err
}
