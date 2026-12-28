package minecraft

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Thrashy190/respawn/internal/games"
	"github.com/Thrashy190/respawn/internal/store"
)

// Bedrock is the Minecraft of consoles, phones and Windows, in itzg/minecraft-bedrock-server.
type Bedrock struct {
	// Links is where Mojang says which version is the current one, and only that one.
	Links string
	// Tracker is a list of the versions there have been, kept by the community. The image uses it too.
	Tracker string

	versions memory
}

func NewBedrock() *Bedrock {
	return &Bedrock{
		Links:   "https://net.web.minecraft-services.net/api/v1.0/download/links",
		Tracker: "https://raw.githubusercontent.com/kittizz/bedrock-server-downloads/refs/heads/main/bedrock-server-downloads.json",
	}
}

func (*Bedrock) Traits() games.Traits {
	return games.Traits{
		ID: "bedrock", Name: "Bedrock", About: "For people on a console, a phone or Minecraft for Windows. Java players cannot join.",
		Account:  "Xbox gamertag",
		Options:  []games.Option{seed},
		Software: []games.Software{{ID: "bedrock", Name: "Bedrock", About: "Mojang's own server. Consoles update by themselves, so keep it on the newest version."}},
	}
}

var bedrockFile = regexp.MustCompile(`bedrock-server-([0-9.]+)\.zip`)

func (b *Bedrock) Versions(ctx context.Context, _ string) ([]string, error) {
	return b.versions.get("", func() ([]string, error) {
		var out []string
		add := func(url string) {
			if found := bedrockFile.FindStringSubmatch(url); found != nil {
				if _, ok := parseVersion(found[1]); ok {
					out = append(out, found[1])
				}
			}
		}
		var links struct {
			Result struct {
				Links []struct{ DownloadType, DownloadURL string }
			}
		}
		errLinks := getJSON(ctx, b.Links, &links)
		for _, l := range links.Result.Links {
			if l.DownloadType == "serverBedrockLinux" {
				add(l.DownloadURL)
			}
		}
		var tracker struct {
			Release map[string]struct{ Linux struct{ URL string } }
		}
		errTracker := getJSON(ctx, b.Tracker, &tracker)
		for _, v := range tracker.Release {
			add(v.Linux.URL)
		}
		if len(out) == 0 {
			return nil, fmt.Errorf("list the versions of Bedrock: %w", errors.Join(errLinks, errTracker, errors.New("none found")))
		}
		// Old ones are of little use: a player's game only joins its own version
		out = newestFirst(out)
		return out[:min(len(out), 15)], nil
	})
}

func (*Bedrock) Older(a, b string) bool { return compareVersions(a, b) < 0 }

func (*Bedrock) SendsName(string) bool { return false }

func (*Bedrock) Container(s store.Server, players []store.Player, _ []store.Mod) games.Container {
	var names []string
	for _, p := range players {
		names = append(names, p.Name)
	}
	return games.Container{
		Image: "itzg/minecraft-bedrock-server:latest",
		// A new volume belongs to root, and the image would then run the game as root
		Entrypoint: []string{"sh", "-c", "chown 1000:1000 /data && exec /opt/demoter-entry.sh"},
		Env: []string{
			"EULA=TRUE", // accepted when the server was created
			"UID=1000", "GID=1000",
			"VERSION=" + s.Version,
			"SERVER_NAME=" + s.Name,
			fmt.Sprintf("MAX_PLAYERS=%d", s.MaxPlayers),
			"LEVEL_NAME=" + level,
			"LEVEL_SEED=" + s.Options["seed"],
			// Microsoft confirms that each player is who they say
			"ONLINE_MODE=true",
			"ALLOW_LIST=true",
			"ALLOW_LIST_USERS=" + strings.Join(names, ","),
		},
		DataDir: dataDir, Port: 19132, UDP: true,
		ExtraMB: 256,
		Skip:    []string{"data/bedrock_server-", "data/backup-pre-", "data/premium_cache/", "data/.downloads/", "data/.tmp/"},
	}
}

// level is the world's folder.
const level = "Bedrock level"

var gamertag = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} _'#-]{0,19}$`)

// FindPlayer takes the gamertag as it is written: nobody can be asked about it without an account. The server learns
// who it is the first time they join. The id is made from the name, which Xbox does not tell upper from lower case in.
func (*Bedrock) FindPlayer(_ context.Context, name string) (store.Player, error) {
	if !gamertag.MatchString(name) {
		return store.Player{}, games.Invalid("a gamertag has up to 20 letters, numbers and spaces")
	}
	id := uuid.NewSHA1(uuid.NameSpaceOID, []byte("xbox:"+strings.ToLower(name)))
	return store.Player{UUID: id.String(), Name: name}, nil
}

// tell writes a command to the game's console. What it answers goes to its log. The game's own user has to do it:
// without privileges, not even root can reach another user's process.
func tell(ctx context.Context, sh games.Shell, command string) error {
	_, err := sh.Exec(ctx, "setpriv", "--reuid=1000", "--regid=1000", "--clear-groups", "send-command", command)
	return err
}

func (*Bedrock) Command(ctx context.Context, sh games.Shell, command string) (string, error) {
	return "", tell(ctx, sh, command)
}

func (*Bedrock) Refuse(name string) error {
	switch name {
	case "stop":
		return games.Invalid("use the panel's buttons to stop the server")
	case "allowlist", "whitelist":
		return games.Invalid("use the Players tab: it is what counts when the server starts")
	case "save":
		return games.Invalid("use the Backups tab")
	}
	return nil
}

func (*Bedrock) Allow(ctx context.Context, sh games.Shell, p store.Player, in bool) error {
	if in {
		return tell(ctx, sh, `allowlist add "`+p.Name+`"`)
	}
	// Taking someone off the list does not throw them out
	return errors.Join(tell(ctx, sh, `allowlist remove "`+p.Name+`"`), tell(ctx, sh, `kick "`+p.Name+`"`))
}

// SetOp is not offered (Traits.Operators): the server only takes a number that Xbox does not give without an account.
func (*Bedrock) SetOp(context.Context, games.Shell, store.Player, bool) error { return nil }

var bedrockOnline = regexp.MustCompile(`online=(\d+)`)

// Online asks from the outside, like a player's list of servers. Names would only come through the log.
func (*Bedrock) Online(ctx context.Context, sh games.Shell) (*games.Online, error) {
	out, err := sh.Exec(ctx, "mc-monitor", "status-bedrock", "--host", "127.0.0.1", "--port", "19132")
	if err != nil {
		return nil, err
	}
	found := bedrockOnline.FindStringSubmatch(out)
	if found == nil {
		return nil, nil
	}
	n, _ := strconv.Atoi(found[1])
	return &games.Online{Count: n, Names: []string{}}, nil
}

// Hold asks the game to stop changing the world's files and waits until the log says they are ready, with how much of
// each one to copy.
func (*Bedrock) Hold(ctx context.Context, sh games.Shell) (games.Held, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	r, w := io.Pipe()
	defer r.Close()
	go func() { w.CloseWithError(errors.Join(sh.Follow(ctx, w), io.ErrUnexpectedEOF)) }()

	if err := tell(ctx, sh, "save hold"); err != nil {
		return games.Held{}, err
	}
	go func() { // it only says so when asked
		for ctx.Err() == nil {
			_ = tell(ctx, sh, "save query")
			select {
			case <-ctx.Done():
			case <-time.After(time.Second):
			}
		}
	}()
	return readHeld(r)
}

func readHeld(log io.Reader) (games.Held, error) {
	const folder = "data/worlds/"
	lines := bufio.NewScanner(log)
	lines.Buffer(nil, 4<<20) // a big world has thousands of files, all in one line
	ready := false
	for lines.Scan() {
		if !ready {
			ready = strings.Contains(lines.Text(), "Files are now ready to be copied")
			continue
		}
		sizes := map[string]int64{}
		for part := range strings.SplitSeq(lines.Text(), ", ") {
			i := strings.LastIndexByte(part, ':')
			if i < 0 {
				break
			}
			size, err := strconv.ParseInt(strings.TrimSpace(part[i+1:]), 10, 64)
			if err != nil {
				break
			}
			sizes[folder+strings.TrimSpace(part[:i])] = size
		}
		if len(sizes) == 0 {
			return games.Held{}, errors.New("the game did not say which files to copy")
		}
		return games.Held{Sizes: sizes, Folder: folder + level + "/db/"}, nil
	}
	return games.Held{}, fmt.Errorf("the game did not finish saving: %w", lines.Err())
}

func (*Bedrock) Release(ctx context.Context, sh games.Shell) error {
	return tell(ctx, sh, "save resume")
}
