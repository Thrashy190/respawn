package store

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Mod is a Modrinth project a server downloads when it starts: a mod for Fabric or a plugin for Paper.
type Mod struct {
	ProjectID string `json:"projectId"`
	Slug      string `json:"slug"`
	Title     string `json:"title"`
	// OnClient means players need it in their game too.
	OnClient bool `json:"onClient"`
}

func (s *Store) Mods(ctx context.Context, serverID string) ([]Mod, error) {
	rows, err := s.pool.Query(ctx, `SELECT project_id, slug, title, on_client FROM mods WHERE server_id = $1 ORDER BY lower(title)`, serverID)
	if err != nil {
		return nil, translate(err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Mod])
	return list, translate(err)
}

func (s *Store) AddMod(ctx context.Context, serverID string, m Mod) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO mods (server_id, project_id, slug, title, on_client) VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT DO NOTHING`, serverID, m.ProjectID, m.Slug, m.Title, m.OnClient)
	return translate(err)
}

func (s *Store) DeleteMod(ctx context.Context, serverID, projectID string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM mods WHERE server_id = $1 AND project_id = $2`, serverID, projectID)
	return translate(err)
}
