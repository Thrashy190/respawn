package games

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/Thrashy190/respawn/internal/docker"
	"github.com/Thrashy190/respawn/internal/store"
)

const (
	image = "itzg/minecraft-server"
	// overheadMB is what Java needs besides the memory of the game itself.
	overheadMB = 1024
	gamePort   = 25565
	dataDir    = "/data"
)

var notInNames = regexp.MustCompile(`[^a-z0-9]+`)

// containerName is what the server's container is called in Docker's lists: respawn-minecraft-survival-7b5a. The start
// of the id keeps apart two servers whose names read the same there, even of two Respawns on one Docker.
func containerName(s store.Server) string {
	name := strings.Trim(notInNames.ReplaceAllString(strings.ToLower(s.Name), "-"), "-")
	if name != "" {
		name += "-"
	}
	return "respawn-minecraft-" + name + s.ID[:4]
}

// parseVersion reads "1.21.11" or "26.4" as numbers. ok is false for snapshots and anything else.
func parseVersion(v string) (out [3]int, ok bool) {
	parts := strings.Split(v, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

// compareVersions is negative when a is older than b, and positive when it is newer.
func compareVersions(a, b string) int {
	va, _ := parseVersion(a)
	vb, _ := parseVersion(b)
	for i := range va {
		if va[i] != vb[i] {
			return va[i] - vb[i]
		}
	}
	return 0
}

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

// minecraftSpec describes the container of a server. It is made again on each start, so a change in the settings
// needs only a restart; the world is in the volume.
func minecraftSpec(s store.Server, players []store.Player, mods []store.Mod, cfg Config) docker.Spec {
	var whitelist, ops []string
	for _, p := range players {
		whitelist = append(whitelist, p.UUID)
		if p.Op {
			ops = append(ops, p.UUID)
		}
	}
	var projects []string
	for _, mod := range mods {
		// The most stable version there is for this Minecraft: some mods only have betas
		projects = append(projects, mod.ProjectID+":alpha+")
	}
	return docker.Spec{
		Name:     s.Container,
		ServerID: s.ID,
		Image:    image + ":" + javaFor(s.Version),
		Env: []string{
			"EULA=TRUE", // accepted when the server was created
			"TYPE=" + strings.ToUpper(s.Software),
			"VERSION=" + s.Version,
			fmt.Sprintf("MEMORY=%dM", s.MemoryMB),
			fmt.Sprintf("MAX_PLAYERS=%d", s.MaxPlayers),
			"MOTD=" + s.Name,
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
		Network:  cfg.Network,
		Volume:   s.Volume,
		Mount:    dataDir,
		HostIP:   cfg.Bind,
		HostPort: s.Port,
		Port:     gamePort,
		MemoryMB: s.MemoryMB + overheadMB,
	}
}
