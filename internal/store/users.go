package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// User is an admin of Respawn.
type User struct {
	ID        string    `json:"id"`
	Username  string    `json:"username"`
	CreatedAt time.Time `json:"createdAt"`
}

const userColumns = `users.id::text, users.username, users.created_at`

func (s *Store) oneUser(ctx context.Context, sql string, args ...any) (User, error) {
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return User{}, translate(err)
	}
	u, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[User])
	return u, translate(err)
}

// CountUsers says how many accounts there are.
func (s *Store) CountUsers(ctx context.Context) (n int, err error) {
	err = s.pool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&n)
	return n, err
}

// Users lists every account.
func (s *Store) Users(ctx context.Context) ([]User, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+userColumns+` FROM users ORDER BY username`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[User])
}

// CreateUser adds an account that signs in with a password.
func (s *Store) CreateUser(ctx context.Context, username, passwordHash string) (User, error) {
	return s.oneUser(ctx, `INSERT INTO users (username, password_hash) VALUES (lower($1), $2) RETURNING `+userColumns, username, passwordHash)
}

// Credentials returns an account and its password hash.
func (s *Store) Credentials(ctx context.Context, username string) (User, string, error) {
	var u User
	var hash string
	err := s.pool.QueryRow(ctx, `SELECT `+userColumns+`, password_hash FROM users WHERE username = lower($1) AND password_hash <> ''`, username).
		Scan(&u.ID, &u.Username, &u.CreatedAt, &hash)
	return u, hash, translate(err)
}

// SetPassword changes a password and signs the account out everywhere.
func (s *Store) SetPassword(ctx context.Context, username, passwordHash string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var id string
		err := tx.QueryRow(ctx, `UPDATE users SET password_hash = $2 WHERE username = lower($1) AND password_hash <> '' RETURNING id::text`, username, passwordHash).Scan(&id)
		if err != nil {
			return translate(err)
		}
		_, err = tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1`, id)
		return err
	})
}

// DeleteUser removes an account and its sessions.
func (s *Store) DeleteUser(ctx context.Context, username string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM users WHERE username = lower($1)`, username)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// CreateSession signs a user in until expires, and forgets the sessions that already ended.
func (s *Store) CreateSession(ctx context.Context, tokenHash []byte, userID string, expires time.Time) error {
	if _, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE expires_at < now()`); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`, tokenHash, userID, expires)
	return err
}

// SessionUser returns who a live session belongs to.
func (s *Store) SessionUser(ctx context.Context, tokenHash []byte) (User, error) {
	return s.oneUser(ctx, `SELECT `+userColumns+` FROM sessions JOIN users ON users.id = sessions.user_id
		WHERE token_hash = $1 AND expires_at > now()`, tokenHash)
}

// DeleteSession signs a session out.
func (s *Store) DeleteSession(ctx context.Context, tokenHash []byte) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, tokenHash)
	return err
}
