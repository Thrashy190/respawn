package games

import (
	"context"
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

// modder returns who knows the server's mods, or why it takes none.
func (m *Manager) modder(ctx context.Context, id string) (store.Server, Modder, error) {
	s, err := m.store.Server(ctx, id)
	if err != nil {
		return s, nil, err
	}
	k, err := m.kind(s.Software)
	if err != nil {
		return s, nil, err
	}
	mods, ok := k.edition.(Modder)
	if !ok || k.Mods == "" {
		return s, nil, Invalid("%s takes no mods", k.Name)
	}
	return s, mods, nil
}

// SearchMods looks for what works on the server.
func (m *Manager) SearchMods(ctx context.Context, id, query string) ([]Found, error) {
	s, mods, err := m.modder(ctx, id)
	if err != nil {
		return nil, err
	}
	return mods.SearchMods(ctx, s.Software, s.Version, query)
}

func (m *Manager) Mods(ctx context.Context, id string) ([]store.Mod, error) {
	return m.store.Mods(ctx, id)
}

var projectRule = regexp.MustCompile(`^[A-Za-z0-9]{1,16}$`)

// AddMod puts a project on the server's list. It is downloaded, with what it depends on, at the next start.
func (m *Manager) AddMod(ctx context.Context, id, projectID string) error {
	s, mods, err := m.modder(ctx, id)
	if err != nil {
		return err
	}
	if !projectRule.MatchString(projectID) {
		return Invalid("that is not a mod")
	}
	mod, err := mods.Mod(ctx, projectID)
	if err != nil {
		return err
	}
	ok, err := mods.ModFits(ctx, mod.ProjectID, s.Software, s.Version)
	if err != nil {
		return err
	}
	if !ok {
		return Invalid("%s has no version for %s %s", mod.Title, s.Software, s.Version)
	}
	return m.store.AddMod(ctx, id, mod)
}

// checkMods refuses a version that some of the server's mods do not have yet: it would not start.
func (m *Manager) checkMods(ctx context.Context, s store.Server, version string) error {
	list, err := m.store.Mods(ctx, s.ID)
	if err != nil || len(list) == 0 {
		return err
	}
	_, mods, err := m.modder(ctx, s.ID)
	if err != nil {
		return err
	}
	var missing []string
	for _, mod := range list {
		ok, err := mods.ModFits(ctx, mod.ProjectID, s.Software, version)
		if err != nil {
			return err
		}
		if !ok {
			missing = append(missing, mod.Title)
		}
	}
	if len(missing) > 0 {
		return Invalid("not ready for %s yet: %s", version, strings.Join(missing, ", "))
	}
	return nil
}

func (m *Manager) RemoveMod(ctx context.Context, id, projectID string) error {
	return m.store.DeleteMod(ctx, id, projectID)
}
