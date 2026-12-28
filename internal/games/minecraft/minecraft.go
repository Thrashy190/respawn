// Package minecraft runs Minecraft servers: Java, with Paper, Fabric or the plain game, and Bedrock.
package minecraft

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Thrashy190/respawn/internal/games"
)

// Game is Minecraft as the rest of Respawn sees it.
func Game() games.Game {
	return games.Game{
		ID: "minecraft", Name: "Minecraft",
		Terms:    games.Terms{Name: "Minecraft's EULA", URL: "https://aka.ms/MinecraftEULA"},
		Editions: []games.Edition{NewJava(), NewBedrock()},
	}
}

const dataDir = "/data"

// seed works the same in both editions: the same one gives nearly the same land.
var seed = games.Option{ID: "seed", Name: "Seed", Hint: "Decides what the world looks like. Leave it empty for a random one.", MaxLength: 100}

// parseVersion reads "1.21.11", "26.4" or Bedrock's "1.26.71.1" as numbers. ok is false for snapshots and anything else.
func parseVersion(v string) (out [4]int, ok bool) {
	parts := strings.Split(v, ".")
	if len(parts) < 2 || len(parts) > 4 {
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
	return slices.Compare(va[:], vb[:])
}

func newestFirst(versions []string) []string {
	slices.SortFunc(versions, func(a, b string) int { return compareVersions(b, a) })
	return slices.Compact(versions)
}

// memory keeps lists of versions for an hour.
type memory struct {
	mu   sync.Mutex
	kept map[string]list
}

type list struct {
	versions []string
	at       time.Time
}

func (m *memory) get(key string, fetch func() ([]string, error)) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if hit, ok := m.kept[key]; ok && time.Since(hit.at) < time.Hour {
		return hit.versions, nil
	}
	versions, err := fetch()
	if err != nil {
		return nil, err
	}
	if m.kept == nil {
		m.kept = map[string]list{}
	}
	m.kept[key] = list{versions, time.Now()}
	return versions, nil
}

var web = &http.Client{Timeout: 10 * time.Second}

func getJSON(ctx context.Context, url string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "respawn")
	res, err := web.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return &statusError{res.StatusCode}
	}
	return json.NewDecoder(http.MaxBytesReader(nil, res.Body, 16<<20)).Decode(v)
}

type statusError struct{ code int }

func (e *statusError) Error() string { return "answered " + http.StatusText(e.code) }
