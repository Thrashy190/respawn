package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// ErrNoPorts means every port Respawn may use has a server.
var ErrNoPorts = errors.New("every port in RESPAWN_PORTS is taken")

// Server is a game server Respawn manages.
type Server struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Software   string `json:"software"`
	Version    string `json:"version"`
	MemoryMB   int    `json:"memoryMb"`
	MaxPlayers int    `json:"maxPlayers"`
	Port       int    `json:"port"`
	Address    string `json:"address"`
	Volume     string `json:"-"`
	Container  string `json:"-"`
	// Options are what the game let one choose when the server was made, such as the seed.
	Options map[string]string `json:"options"`
	// IdleMinutes is how long it stays on with nobody playing; 0 is for ever.
	IdleMinutes int `json:"idleMinutes"`
	// Wake lets its players turn it on by trying to join.
	Wake      bool      `json:"wake"`
	CreatedAt time.Time `json:"createdAt"`
}

// NewServer is what it takes to create a Server.
type NewServer struct {
	Name       string
	Software   string
	Version    string
	MemoryMB   int
	MaxPlayers int
	Options    map[string]string
}

// ServerPatch changes the fields that are not nil.
type ServerPatch struct {
	Name        *string `json:"name"`
	Version     *string `json:"version"`
	MemoryMB    *int    `json:"memoryMb"`
	MaxPlayers  *int    `json:"maxPlayers"`
	Address     *string `json:"address"`
	IdleMinutes *int    `json:"idleMinutes"`
	Wake        *bool   `json:"wake"`
}

// In the order of Server's fields: RowToStructByPos matches them by position.
const serverColumns = `id::text, name, software, version, memory_mb, max_players, port, address, volume, container, options, idle_minutes, wake, created_at`

func (s *Store) oneServer(ctx context.Context, sql string, args ...any) (Server, error) {
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return Server{}, translate(err)
	}
	srv, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Server])
	return srv, translate(err)
}

// CreateServer saves a server on the first free port from firstPort to lastPort.
func (s *Store) CreateServer(ctx context.Context, in NewServer, firstPort, lastPort int) (Server, error) {
	var port *int
	err := s.pool.QueryRow(ctx, `SELECT min(p) FROM generate_series($1::int, $2::int) AS p
		WHERE p NOT IN (SELECT port FROM servers)`, firstPort, lastPort).Scan(&port)
	if err != nil {
		return Server{}, err
	}
	if port == nil {
		return Server{}, ErrNoPorts
	}
	// Two people creating at once may pick the same port: the UNIQUE constraint refuses the second
	return s.oneServer(ctx, `WITH new AS (SELECT gen_random_uuid() AS id)
		INSERT INTO servers (id, name, software, version, memory_mb, max_players, port, volume, container, options)
		SELECT id, $1, $2, $3, $4, $5, $6, 'respawn-' || id, 'respawn-' || id, coalesce($7::jsonb, '{}') FROM new
		RETURNING `+serverColumns, in.Name, in.Software, in.Version, in.MemoryMB, in.MaxPlayers, *port, in.Options)
}

// Servers lists every server by name.
func (s *Store) Servers(ctx context.Context) ([]Server, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+serverColumns+` FROM servers ORDER BY lower(name)`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Server])
}

func (s *Store) Server(ctx context.Context, id string) (Server, error) {
	return s.oneServer(ctx, `SELECT `+serverColumns+` FROM servers WHERE id = $1`, id)
}

func (s *Store) UpdateServer(ctx context.Context, id string, p ServerPatch) (Server, error) {
	return s.oneServer(ctx, `UPDATE servers SET
			name        = coalesce($2, name),
			version     = coalesce($3, version),
			memory_mb   = coalesce($4, memory_mb),
			max_players = coalesce($5, max_players),
			address     = coalesce($6, address),
			idle_minutes = coalesce($7, idle_minutes),
			wake        = coalesce($8, wake)
		WHERE id = $1 RETURNING `+serverColumns, id, p.Name, p.Version, p.MemoryMB, p.MaxPlayers, p.Address, p.IdleMinutes, p.Wake)
}

// SetContainer keeps the name of the server's container.
func (s *Store) SetContainer(ctx context.Context, id, container string) error {
	_, err := s.pool.Exec(ctx, `UPDATE servers SET container = $2 WHERE id = $1`, id, container)
	return translate(err)
}

func (s *Store) DeleteServer(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM servers WHERE id = $1`, id)
	return err
}
