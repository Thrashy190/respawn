package store

import (
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	// ErrNotFound means no row matches.
	ErrNotFound = errors.New("not found")
	// ErrConflict means the value is already taken.
	ErrConflict = errors.New("already exists")
	// ErrInvalid means Postgres refused a value.
	ErrInvalid = errors.New("invalid value")
)

// translate turns Postgres's errors into the ones above, so no other package has to know about them.
// The codes are in https://www.postgresql.org/docs/current/errcodes-appendix.html
func translate(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "23505": // unique_violation
			return ErrConflict
		case "23514", "22P02": // check_violation, invalid_text_representation (such as a bad uuid)
			return ErrInvalid
		}
	}
	return err
}
