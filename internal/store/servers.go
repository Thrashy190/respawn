package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// Server is a game server Respawn manages.
type Server struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Software  string    `json:"software"`
	Version   string    `json:"version"`
	MemoryMB  int       `json:"memoryMb"`
	CreatedAt time.Time `json:"createdAt"`
}

// NewServer is what it takes to create a Server.
type NewServer struct {
	Name     string
	Software string
	Version  string
	MemoryMB int
}

// CreateServer saves a server and returns it with its id.
func (s *Store) CreateServer(ctx context.Context, in NewServer) (Server, error) {
	rows, err := s.pool.Query(ctx, `
		INSERT INTO servers (name, software, version, memory_mb)
		VALUES ($1, $2, $3, $4)
		RETURNING id::text, name, software, version, memory_mb, created_at`,
		in.Name, in.Software, in.Version, in.MemoryMB)
	if err != nil {
		return Server{}, err
	}
	srv, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Server])
	return srv, translate(err)
}

// Servers lists every server by name.
func (s *Store) Servers(ctx context.Context) ([]Server, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, name, software, version, memory_mb, created_at
		FROM servers ORDER BY name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Server])
}
