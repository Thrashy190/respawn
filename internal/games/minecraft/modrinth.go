package minecraft

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/Thrashy190/respawn/internal/games"
	"github.com/Thrashy190/respawn/internal/store"
)

// SearchMods looks on Modrinth for what works with a software and a version, and on a server at all.
func (j *Java) SearchMods(ctx context.Context, software, version, query string) ([]games.Found, error) {
	// Modrinth joins the inner lists with "or" and the outer one with "and"
	facets, _ := json.Marshal([][]string{
		{"categories:" + software},
		{"versions:" + version},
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
	if err := getJSON(ctx, j.Modrinth+"/search?"+q.Encode(), &res); err != nil {
		return nil, fmt.Errorf("search Modrinth: %w", err)
	}
	out := make([]games.Found, 0, len(res.Hits))
	for _, h := range res.Hits {
		out = append(out, games.Found{
			Mod:         store.Mod{ProjectID: h.ProjectID, Slug: h.Slug, Title: h.Title, OnClient: h.ClientSide == "required"},
			Description: h.Description, Icon: h.IconURL, Downloads: h.Downloads,
		})
	}
	return out, nil
}

func (j *Java) Mod(ctx context.Context, projectID string) (store.Mod, error) {
	var p struct {
		ID         string
		Slug       string
		Title      string
		ClientSide string `json:"client_side"`
	}
	err := getJSON(ctx, j.Modrinth+"/project/"+projectID, &p)
	var status *statusError
	if errors.As(err, &status) && status.code == http.StatusNotFound {
		return store.Mod{}, games.Invalid("that is not a Modrinth project")
	}
	if err != nil {
		return store.Mod{}, fmt.Errorf("ask Modrinth about a mod: %w", err)
	}
	return store.Mod{ProjectID: p.ID, Slug: p.Slug, Title: p.Title, OnClient: p.ClientSide == "required"}, nil
}

func (j *Java) ModFits(ctx context.Context, projectID, software, version string) (bool, error) {
	q := url.Values{"loaders": {`["` + software + `"]`}, "game_versions": {`["` + version + `"]`}}
	var versions []struct{ ID string }
	if err := getJSON(ctx, j.Modrinth+"/project/"+projectID+"/version?"+q.Encode(), &versions); err != nil {
		return false, fmt.Errorf("ask Modrinth for a mod's versions: %w", err)
	}
	return len(versions) > 0, nil
}
