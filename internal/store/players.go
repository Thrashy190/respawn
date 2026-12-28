package store

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Player may join a server.
type Player struct {
	UUID string `json:"uuid"`
	Name string `json:"name"`
	Op   bool   `json:"op"`
}

func (s *Store) Players(ctx context.Context, serverID string) ([]Player, error) {
	rows, err := s.pool.Query(ctx, `SELECT uuid::text, name, op FROM players WHERE server_id = $1 ORDER BY lower(name)`, serverID)
	if err != nil {
		return nil, translate(err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Player])
	return list, translate(err)
}

// SetPlayer adds a player, or changes the one with that uuid.
func (s *Store) SetPlayer(ctx context.Context, serverID string, p Player) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO players (server_id, uuid, name, op) VALUES ($1, $2, $3, $4)
		ON CONFLICT (server_id, uuid) DO UPDATE SET name = excluded.name, op = excluded.op`, serverID, p.UUID, p.Name, p.Op)
	return translate(err)
}

func (s *Store) DeletePlayer(ctx context.Context, serverID, uuid string) (Player, error) {
	rows, err := s.pool.Query(ctx, `DELETE FROM players WHERE server_id = $1 AND uuid = $2 RETURNING uuid::text, name, op`, serverID, uuid)
	if err != nil {
		return Player{}, translate(err)
	}
	p, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Player])
	return p, translate(err)
}
