package games

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"
)

// oldest is the first version offered: older ones need a Java that no longer gets fixes.
const oldest = "1.17"

// Catalog knows which versions each software has, from its own project.
type Catalog struct {
	Mojang string
	Paper  string
	Fabric string
	// Profiles finds a player by name.
	Profiles string
	// Modrinth has the mods and plugins.
	Modrinth string

	client *http.Client
	mu     sync.Mutex
	cache  map[string]cached
}

type cached struct {
	versions []string
	at       time.Time
}

func NewCatalog() *Catalog {
	return &Catalog{
		Mojang:   "https://piston-meta.mojang.com/mc/game/version_manifest_v2.json",
		Paper:    "https://fill.papermc.io/v3/projects/paper",
		Fabric:   "https://meta.fabricmc.net/v2/versions/game",
		Profiles: "https://api.mojang.com/users/profiles/minecraft/",
		Modrinth: "https://api.modrinth.com/v2",
		client:   &http.Client{Timeout: 10 * time.Second},
		cache:    map[string]cached{},
	}
}

// Versions lists the releases of a software, newest first. The answer is kept for an hour.
func (c *Catalog) Versions(ctx context.Context, software string) ([]string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if hit, ok := c.cache[software]; ok && time.Since(hit.at) < time.Hour {
		return hit.versions, nil
	}
	var all []string
	var err error
	switch software {
	case "vanilla":
		var res struct {
			Versions []struct{ ID string }
		}
		err = getJSON(ctx, c.client, c.Mojang, &res)
		for _, v := range res.Versions {
			all = append(all, v.ID)
		}
	case "paper":
		var res struct{ Versions map[string][]string }
		err = getJSON(ctx, c.client, c.Paper, &res)
		for _, group := range res.Versions {
			all = append(all, group...)
		}
	case "fabric":
		var res []struct{ Version string }
		err = getJSON(ctx, c.client, c.Fabric, &res)
		for _, v := range res {
			all = append(all, v.Version)
		}
	default:
		return nil, invalid("choose vanilla, paper or fabric")
	}
	if err != nil {
		return nil, fmt.Errorf("list the versions of %s: %w", software, err)
	}

	// Snapshots and release candidates have letters, which parseVersion refuses
	versions := slices.DeleteFunc(all, func(v string) bool {
		_, ok := parseVersion(v)
		return !ok || compareVersions(v, oldest) < 0
	})
	slices.SortFunc(versions, func(a, b string) int { return compareVersions(b, a) })
	c.cache[software] = cached{versions, time.Now()}
	return versions, nil
}

func getJSON(ctx context.Context, client *http.Client, url string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "respawn")
	res, err := client.Do(req)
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
