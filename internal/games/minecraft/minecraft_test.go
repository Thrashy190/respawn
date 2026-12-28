package minecraft

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Thrashy190/respawn/internal/games"
	"github.com/Thrashy190/respawn/internal/store"
)

// answers gives each path a fixed answer, from this machine.
func answers(t *testing.T, paths map[string]string) string {
	mux := http.NewServeMux()
	for path, body := range paths {
		mux.HandleFunc(path, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) })
	}
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv.URL
}

func fakeJava(t *testing.T) *Java {
	at := answers(t, map[string]string{
		"/mojang":              `{"versions":[{"id":"26.4.1"},{"id":"26.4.1-rc-4"},{"id":"1.21.11"},{"id":"1.8.9"}]}`,
		"/paper":               `{"versions":{"1.21":["1.21.9","1.21.11","1.21.11-rc3"],"26.4":["26.4.1","26.4"],"1.16":["1.16.5"]}}`,
		"/fabric":              `[{"version":"26.4.1","stable":true},{"version":"26.4-pre-3","stable":false}]`,
		"/profiles/ada":        `{"id":"853c80ef3c3749fdaa49938b674adae6","name":"Ada"}`,
		"/modrinth/search":     `{"hits":[{"project_id":"P1","slug":"lithium","title":"Lithium","client_side":"optional"}]}`,
		"/modrinth/project/P1": `{"id":"P1","slug":"lithium","title":"Lithium","client_side":"required"}`,
	})
	return &Java{Mojang: at + "/mojang", Paper: at + "/paper", Fabric: at + "/fabric", Profiles: at + "/profiles/", Modrinth: at + "/modrinth"}
}

// fakeShell keeps what the game was told, and answers.
type fakeShell struct {
	mu     sync.Mutex
	told   []string
	answer string
	log    string
}

func (f *fakeShell) Exec(_ context.Context, cmd ...string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.told = append(f.told, strings.Join(cmd, " "))
	return f.answer, nil
}

func (f *fakeShell) Follow(_ context.Context, w io.Writer) error {
	_, err := io.WriteString(w, f.log)
	return err
}

func TestJavaVersions(t *testing.T) {
	j := fakeJava(t)
	for software, want := range map[string][]string{
		"paper": {"26.4.1", "26.4", "1.21.11", "1.21.9"}, "vanilla": {"26.4.1", "1.21.11"}, "fabric": {"26.4.1"},
	} {
		if got, err := j.Versions(context.Background(), software); err != nil || !slices.Equal(got, want) {
			t.Errorf("Versions(%s) = %v, %v, want %v", software, got, err, want)
		}
	}
}

func TestJavaFor(t *testing.T) {
	for version, want := range map[string]string{
		"1.17": "java17", "1.20.4": "java17", "1.20.5": "java21", "1.21": "java21", "1.21.11": "java21", "26.1.1": "java25", "26.4.1": "java25",
	} {
		if got := javaFor(version); got != want {
			t.Errorf("javaFor(%s) = %s, want %s", version, got, want)
		}
	}
}

func TestJavaContainer(t *testing.T) {
	s := store.Server{Software: "paper", Version: "26.4.1", Options: map[string]string{"seed": "-7"}}
	c := NewJava().Container(s, []store.Player{{UUID: "u1"}, {UUID: "u2", Op: true}}, []store.Mod{{ProjectID: "P1"}, {ProjectID: "P2"}})
	for _, want := range []string{"TYPE=PAPER", "SEED=-7", "ONLINE_MODE=TRUE", "WHITELIST=u1,u2", "OPS=u2", "MODRINTH_PROJECTS=P1:alpha+,P2:alpha+"} {
		if !slices.Contains(c.Env, want) {
			t.Errorf("%s is missing from %q", want, c.Env)
		}
	}
}

func TestJavaPlayers(t *testing.T) {
	j := fakeJava(t)
	ctx := context.Background()
	if p, err := j.FindPlayer(ctx, "ada"); err != nil || p.Name != "Ada" {
		t.Errorf("FindPlayer = %+v, %v", p, err)
	}
	var wrong *games.InvalidError
	for _, name := range []string{"nobody", "../x", ""} {
		if _, err := j.FindPlayer(ctx, name); !errors.As(err, &wrong) {
			t.Errorf("%q gave %v", name, err)
		}
	}
	sh := &fakeShell{answer: "There are 2 of a max of 10 players online: \u00a7aAda, Grace\n"}
	on, err := j.Online(ctx, sh)
	if err != nil || on.Count != 2 || !slices.Equal(on.Names, []string{"Ada", "Grace"}) {
		t.Errorf("Online = %+v, %v", on, err)
	}
	for _, name := range []string{"stop", "whitelist", "op"} {
		if j.Refuse(name) == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestModrinth(t *testing.T) {
	j := fakeJava(t)
	ctx := context.Background()
	if found, err := j.SearchMods(ctx, "paper", "26.4", "lith"); err != nil || len(found) != 1 || found[0].Title != "Lithium" || found[0].OnClient {
		t.Errorf("search = %+v, %v", found, err)
	}
	if mod, err := j.Mod(ctx, "P1"); err != nil || !mod.OnClient {
		t.Errorf("Mod = %+v, %v", mod, err)
	}
	var wrong *games.InvalidError
	if _, err := j.Mod(ctx, "P2"); !errors.As(err, &wrong) {
		t.Errorf("a mod that does not exist gave %v", err)
	}
}

func TestBedrockVersions(t *testing.T) {
	at := answers(t, map[string]string{
		"/links":   `{"result":{"links":[{"downloadType":"serverBedrockWindows","downloadUrl":"https://x/bedrock-server-9.9.9.9.zip"},{"downloadType":"serverBedrockLinux","downloadUrl":"https://x/bedrock-server-1.26.80.2.zip"}]}}`,
		"/tracker": `{"release":{"1.26.9":{"linux":{"url":"https://x/bedrock-server-1.26.9.1.zip"}},"1.26.71":{"linux":{"url":"https://x/bedrock-server-1.26.71.1.zip"}}}}`,
	})
	ctx := context.Background()
	b := &Bedrock{Links: at + "/links", Tracker: at + "/tracker"}
	if got, err := b.Versions(ctx, "bedrock"); err != nil || !slices.Equal(got, []string{"1.26.80.2", "1.26.71.1", "1.26.9.1"}) {
		t.Errorf("Versions = %v, %v", got, err)
	}
	b = &Bedrock{Links: at + "/links", Tracker: at + "/gone"}
	if got, err := b.Versions(ctx, "bedrock"); err != nil || len(got) != 1 {
		t.Errorf("without the tracker, Versions = %v, %v", got, err)
	}
	b = &Bedrock{Links: at + "/gone", Tracker: at + "/gone"}
	if _, err := b.Versions(ctx, "bedrock"); err == nil {
		t.Error("no list at all was taken as good")
	}
}

func TestBedrockPlayers(t *testing.T) {
	b := NewBedrock()
	ctx := context.Background()
	one, err := b.FindPlayer(ctx, "Ada L")
	if err != nil {
		t.Fatal(err)
	}
	if two, _ := b.FindPlayer(ctx, "ada l"); two.UUID != one.UUID {
		t.Error("the same gamertag gave two players")
	}
	for _, name := range []string{`Ada" "x`, "a,b", "x\nstop", ""} {
		if _, err := b.FindPlayer(ctx, name); err == nil {
			t.Errorf("%q was accepted", name)
		}
	}
	c := b.Container(store.Server{Version: "1.26.71.1"}, []store.Player{one, {Name: "Grace"}}, nil)
	if !slices.Contains(c.Env, "ALLOW_LIST_USERS=Ada L,Grace") || !c.UDP {
		t.Errorf("container = %+v", c)
	}
	on, err := b.Online(ctx, &fakeShell{answer: "127.0.0.1:19132 : version=1.26.71 online=3 max=5"})
	if err != nil || on.Count != 3 {
		t.Errorf("Online = %+v, %v", on, err)
	}
}

func TestBedrockHold(t *testing.T) {
	sh := &fakeShell{log: "[INFO] Saving...\n[INFO] Data saved. Files are now ready to be copied.\nBedrock level/db/CURRENT:16, Bedrock level/level.dat:3057\n[INFO] more\n"}
	held, err := NewBedrock().Hold(context.Background(), sh)
	if err != nil {
		t.Fatal(err)
	}
	if held.Sizes["data/worlds/Bedrock level/db/CURRENT"] != 16 || held.Sizes["data/worlds/Bedrock level/level.dat"] != 3057 || held.Folder != "data/worlds/Bedrock level/db/" {
		t.Errorf("held = %+v", held)
	}
	if !strings.HasSuffix(sh.told[0], "send-command save hold") {
		t.Errorf("the game was told %q", sh.told)
	}
	if _, err := NewBedrock().Hold(context.Background(), &fakeShell{log: "[INFO] Saving...\n"}); err == nil {
		t.Error("a save that did not finish was taken as good")
	}
}
