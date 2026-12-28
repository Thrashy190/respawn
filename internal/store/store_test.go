package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Thrashy190/respawn/internal/store"
	"github.com/Thrashy190/respawn/internal/store/storetest"
)

func TestMigrateTwice(t *testing.T) {
	st := storetest.Open(t)
	if err := st.Migrate(context.Background()); err != nil {
		t.Fatalf("second Migrate() = %v", err)
	}
}

func TestServers(t *testing.T) {
	st := storetest.Open(t)
	ctx := context.Background()
	in := store.NewServer{Name: "survival", Software: "paper", Version: "26.4.1", MemoryMB: 4096, MaxPlayers: 10}

	created, err := st.CreateServer(ctx, in, 25565, 25566)
	if err != nil {
		t.Fatal(err)
	}
	if created.Port != 25565 || created.Volume != "respawn-"+created.ID {
		t.Errorf("created %+v", created)
	}
	if _, err := st.CreateServer(ctx, in, 25565, 25566); !errors.Is(err, store.ErrConflict) {
		t.Errorf("a repeated name gave %v, want ErrConflict", err)
	}
	in.Name, in.MemoryMB = "tiny", 10
	if _, err := st.CreateServer(ctx, in, 25565, 25566); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("10 MB gave %v, want ErrInvalid", err)
	}

	if _, err := st.CreateServer(ctx, in, 25565, 25565); !errors.Is(err, store.ErrNoPorts) {
		t.Errorf("no free port gave %v, want ErrNoPorts", err)
	}

	list, err := st.Servers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Name != "survival" {
		t.Errorf("Servers() = %+v, want only survival", list)
	}
}

func TestSessions(t *testing.T) {
	st := storetest.Open(t)
	ctx := context.Background()
	u, err := st.CreateUser(ctx, "Ada", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if u.Username != "ada" {
		t.Errorf("username = %q, want it in lower case", u.Username)
	}
	live, over := []byte("live"), []byte("over")
	if err := st.CreateSession(ctx, over, u.ID, time.Now().Add(-time.Minute), ""); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SessionUser(ctx, over); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("an ended session gave %v, want ErrNotFound", err)
	}
	if err := st.CreateSession(ctx, live, u.ID, time.Now().Add(time.Hour), ""); err != nil {
		t.Fatal(err)
	}
	if got, err := st.SessionUser(ctx, live); err != nil || got.ID != u.ID {
		t.Errorf("SessionUser = %+v, %v", got, err)
	}
	if err := st.SetPassword(ctx, "ADA", "other"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SessionUser(ctx, live); !errors.Is(err, store.ErrNotFound) {
		t.Error("a new password left the old session open")
	}
}

func TestSSOUser(t *testing.T) {
	st := storetest.Open(t)
	ctx := context.Background()
	if _, err := st.CreateUser(ctx, "ada", "hash"); err != nil {
		t.Fatal(err)
	}
	first, err := st.SSOUser(ctx, "https://auth.example.com/", "sub-1", "ada")
	if err != nil {
		t.Fatalf("a username that a local account has: %v", err)
	}
	again, err := st.SSOUser(ctx, "https://auth.example.com/", "sub-1", "lovelace")
	if err != nil {
		t.Fatal(err)
	}
	if again.ID != first.ID || again.Username != "lovelace" || !again.SSO {
		t.Errorf("second sign-in gave %+v, want the same account renamed", again)
	}
	if _, _, err := st.Credentials(ctx, "lovelace"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("an SSO account has credentials: %v", err)
	}
}
