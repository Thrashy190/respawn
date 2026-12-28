package games

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/Thrashy190/respawn/internal/store"
)

// Found is a mod or plugin in a search.
type Found struct {
	store.Mod
	Description string `json:"description"`
	Icon        string `json:"icon"`
	Downloads   int    `json:"downloads"`
}

// noMods says why a server takes none, or nil when it does.
func noMods(s store.Server) error {
	if s.Software == "vanilla" {
		return invalid("vanilla has no mods: make a Paper or a Fabric server")
	}
	return nil
}

// SearchMods looks on Modrinth for what works on the server: its software, its version, and on a server at all.
func (m *Manager) SearchMods(ctx context.Context, id, query string) ([]Found, error) {
	s, err := m.store.Server(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := noMods(s); err != nil {
		return nil, err
	}
	// Modrinth joins the inner lists with "or" and the outer one with "and"
	facets, _ := json.Marshal([][]string{
		{"categories:" + s.Software},
		{"versions:" + s.Version},
		{"server_side:required", "server_side:optional"},
	})
	q := url.Values{"query": {query}, "limit": {"20"}, "facets": {string(facets)}}
	var res struct {
		Hits []struct {
			ProjectID   string `json:"project_id"`
			Slug        string
			Title       string
			Description string
			IconURL     string `json:"icon_url"`
			Downloads   int
			ClientSide  string `json:"client_side"`
		}
	}
	if err := getJSON(ctx, m.catalog.client, m.catalog.Modrinth+"/search?"+q.Encode(), &res); err != nil {
		return nil, fmt.Errorf("search Modrinth: %w", err)
	}
	out := make([]Found, 0, len(res.Hits))
	for _, h := range res.Hits {
		out = append(out, Found{
			Mod:         store.Mod{ProjectID: h.ProjectID, Slug: h.Slug, Title: h.Title, OnClient: h.ClientSide == "required"},
			Description: h.Description, Icon: h.IconURL, Downloads: h.Downloads,
		})
	}
	return out, nil
}

func (m *Manager) Mods(ctx context.Context, id string) ([]store.Mod, error) {
	return m.store.Mods(ctx, id)
}

var projectRule = regexp.MustCompile(`^[A-Za-z0-9]{1,16}$`)

// AddMod puts a project on the server's list. It is downloaded, with what it depends on, at the next start.
func (m *Manager) AddMod(ctx context.Context, id, projectID string) error {
	s, err := m.store.Server(ctx, id)
	if err != nil {
		return err
	}
	if err := noMods(s); err != nil {
		return err
	}
	if !projectRule.MatchString(projectID) {
		return invalid("that is not a Modrinth project")
	}
	var p struct {
		ID         string
		Slug       string
		Title      string
		ClientSide string `json:"client_side"`
	}
	err = getJSON(ctx, m.catalog.client, m.catalog.Modrinth+"/project/"+projectID, &p)
	var status *statusError
	if errors.As(err, &status) && status.code == http.StatusNotFound {
		return invalid("that is not a Modrinth project")
	}
	if err != nil {
		return fmt.Errorf("ask Modrinth about a mod: %w", err)
	}
	mod := store.Mod{ProjectID: p.ID, Slug: p.Slug, Title: p.Title, OnClient: p.ClientSide == "required"}
	ok, err := m.catalog.modFits(ctx, mod.ProjectID, s.Software, s.Version)
	if err != nil {
		return err
	}
	if !ok {
		return invalid("%s has no version for %s %s", p.Title, s.Software, s.Version)
	}
	return m.store.AddMod(ctx, id, mod)
}

// modFits says whether a project has a version for a software and a Minecraft version.
func (c *Catalog) modFits(ctx context.Context, projectID, software, version string) (bool, error) {
	q := url.Values{"loaders": {`["` + software + `"]`}, "game_versions": {`["` + version + `"]`}}
	var versions []struct{ ID string }
	if err := getJSON(ctx, c.client, c.Modrinth+"/project/"+projectID+"/version?"+q.Encode(), &versions); err != nil {
		return false, fmt.Errorf("ask Modrinth for a mod's versions: %w", err)
	}
	return len(versions) > 0, nil
}

// checkMods refuses a Minecraft version that some of the server's mods do not have yet: it would not start.
func (m *Manager) checkMods(ctx context.Context, s store.Server, version string) error {
	mods, err := m.store.Mods(ctx, s.ID)
	if err != nil {
		return err
	}
	var missing []string
	for _, mod := range mods {
		ok, err := m.catalog.modFits(ctx, mod.ProjectID, s.Software, version)
		if err != nil {
			return err
		}
		if !ok {
			missing = append(missing, mod.Title)
		}
	}
	if len(missing) > 0 {
		return invalid("not ready for %s yet: %s", version, strings.Join(missing, ", "))
	}
	return nil
}

func (m *Manager) RemoveMod(ctx context.Context, id, projectID string) error {
	return m.store.DeleteMod(ctx, id, projectID)
}
