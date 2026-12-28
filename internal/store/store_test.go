package store

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// openTestStore gives each test an empty schema of its own, dropped at the end.
func openTestStore(t *testing.T) *Store {
	t.Helper()
	url := os.Getenv("RESPAWN_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("RESPAWN_TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()

	admin, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)

	var schema string
	if err := admin.pool.QueryRow(ctx, `SELECT 'test_' || replace(gen_random_uuid()::text, '-', '')`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.pool.Exec(ctx, `CREATE SCHEMA `+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.pool.Exec(ctx, `DROP SCHEMA `+schema+` CASCADE`); err != nil {
			t.Error(err)
		}
	})

	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	st := &Store{pool: pool}
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestMigrateTwice(t *testing.T) {
	st := openTestStore(t)
	if err := st.Migrate(context.Background()); err != nil {
		t.Fatalf("second Migrate() = %v", err)
	}
}

func TestServers(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()
	in := NewServer{Name: "survival", Software: "paper", Version: "26.4.1", MemoryMB: 4096}

	created, err := st.CreateServer(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if created.ID == "" {
		t.Error("the server has no id")
	}

	if _, err := st.CreateServer(ctx, in); err == nil {
		t.Error("a repeated name was accepted")
	}

	list, err := st.Servers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Name != "survival" {
		t.Errorf("Servers() = %+v, want only survival", list)
	}
}
