package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// Backup is a copy of a server's world and files.
type Backup struct {
	ID       string `json:"id"`
	ServerID string `json:"serverId"`
	// Version is the Minecraft version it was made with: an older one could not open it.
	Version   string    `json:"version"`
	SizeBytes int64     `json:"sizeBytes"`
	Automatic bool      `json:"automatic"`
	CreatedAt time.Time `json:"createdAt"`
}

const backupColumns = `id::text, server_id::text, version, size_bytes, automatic, created_at`

// Backups lists a server's backups, newest first.
func (s *Store) Backups(ctx context.Context, serverID string) ([]Backup, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+backupColumns+` FROM backups WHERE server_id = $1 ORDER BY created_at DESC`, serverID)
	if err != nil {
		return nil, translate(err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Backup])
	return list, translate(err)
}

func (s *Store) Backup(ctx context.Context, serverID, id string) (Backup, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+backupColumns+` FROM backups WHERE server_id = $1 AND id = $2`, serverID, id)
	if err != nil {
		return Backup{}, translate(err)
	}
	b, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Backup])
	return b, translate(err)
}

func (s *Store) CreateBackup(ctx context.Context, b Backup) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO backups (id, server_id, version, size_bytes, automatic) VALUES ($1, $2, $3, $4, $5)`,
		b.ID, b.ServerID, b.Version, b.SizeBytes, b.Automatic)
	return translate(err)
}

func (s *Store) DeleteBackup(ctx context.Context, serverID, id string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM backups WHERE server_id = $1 AND id = $2`, serverID, id)
	return translate(err)
}

// Restored points a server at the volume a backup was unpacked in, and at the version it was made with.
func (s *Store) Restored(ctx context.Context, serverID, volume, version string) (Server, error) {
	return s.oneServer(ctx, `UPDATE servers SET volume = $2, version = $3 WHERE id = $1 RETURNING `+serverColumns, serverID, volume, version)
}

// RecentBackup is a backup with the name of its server.
type RecentBackup struct {
	Backup
	ServerName string `json:"serverName"`
}

// RecentBackups lists the latest backups of every server, newest first.
func (s *Store) RecentBackups(ctx context.Context, limit int) ([]RecentBackup, error) {
	rows, err := s.pool.Query(ctx, `SELECT b.id::text, b.server_id::text, b.version, b.size_bytes, b.automatic, b.created_at, s.name
		FROM backups b JOIN servers s ON s.id = b.server_id ORDER BY b.created_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, translate(err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[RecentBackup])
	return list, translate(err)
}
