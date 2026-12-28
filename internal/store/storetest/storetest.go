// Package storetest gives tests a Postgres of their own.
package storetest

import (
	"context"
	"net/url"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Thrashy190/respawn/internal/store"
)

// Open returns a store on an empty schema, dropped when the test ends, so tests never see each other's data nor
// touch yours. Without RESPAWN_TEST_DATABASE_URL (make test sets it) the test is skipped.
func Open(t *testing.T) *store.Store {
	t.Helper()
	base := os.Getenv("RESPAWN_TEST_DATABASE_URL")
	if base == "" {
		t.Skip("RESPAWN_TEST_DATABASE_URL is not set: run make test")
	}
	ctx := context.Background()

	admin, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close(ctx) })
	var schema string
	if err := admin.QueryRow(ctx, `SELECT 'test_' || replace(gen_random_uuid()::text, '-', '')`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `CREATE SCHEMA `+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(ctx, `DROP SCHEMA `+schema+` CASCADE`); err != nil {
			t.Error(err)
		}
	})

	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	st, err := store.Open(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	return st
}
