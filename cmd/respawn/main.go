// respawn: a self-hosted panel for game servers.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/Thrashy190/respawn/internal/config"
	"github.com/Thrashy190/respawn/internal/docker"
	"github.com/Thrashy190/respawn/internal/events"
	"github.com/Thrashy190/respawn/internal/games"
	"github.com/Thrashy190/respawn/internal/games/minecraft"
	"github.com/Thrashy190/respawn/internal/games/minecraft/router"
	"github.com/Thrashy190/respawn/internal/server"
	"github.com/Thrashy190/respawn/internal/store"
	"github.com/Thrashy190/respawn/web"
)

// version is set at build time with -ldflags "-X main.version=1.2.3".
var version = "dev"

const usage = `respawn — a panel for game servers

  respawn serve                 start the panel
  respawn router                send Minecraft players to the server whose address they typed
  respawn version
  respawn healthcheck           say whether the panel on this machine works

  respawn user list             list the accounts
  respawn user add NAME         create an account; asks for its password
  respawn user password NAME    change a password and sign that account out
  respawn user delete NAME      delete an account
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "version":
		fmt.Println("respawn", version)
	case "help", "-h", "--help":
		fmt.Print(usage)
	case "serve":
		err = serve()
	case "router":
		err = route()
	case "healthcheck":
		err = healthcheck()
	case "user":
		err = userCommand(os.Args[2:])
	default:
		fmt.Fprintf(os.Stderr, "respawn: unknown command %q\n\n%s", os.Args[1], usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "respawn:", err)
		os.Exit(1)
	}
}

// openStore reads the settings and opens a database with its tables up to date.
func openStore(ctx context.Context) (config.Config, *store.Store, error) {
	cfg, err := config.Load()
	if err != nil {
		return cfg, nil, fmt.Errorf("settings: %w", err)
	}
	st, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return cfg, nil, err
	}
	if err := st.Migrate(ctx); err != nil {
		st.Close()
		return cfg, nil, fmt.Errorf("migrate: %w", err)
	}
	return cfg, st, nil
}

func route() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cfg := config.LoadRouter()
	return router.Serve(ctx, cfg.RouterAddr, cfg.RoutesFile, cfg.PanelURL)
}

func serve() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, st, err := openStore(ctx)
	if err != nil {
		return err
	}
	defer st.Close()
	auth, err := server.NewAuth(ctx, st, cfg)
	if err != nil {
		return err
	}

	dock, err := docker.New()
	if err != nil {
		return fmt.Errorf("Docker: %w", err)
	}
	if err := dock.Ping(ctx); err != nil {
		return fmt.Errorf("can't reach Docker: check DOCKER_HOST: %w", err)
	}
	out := events.New(cfg.EventsURL, cfg.EventsToken)
	defer out.Close() // after the manager, which may still have something to say
	var tell func(events.Event)
	if out != nil {
		tell = out.Send
	}
	manager := games.NewManager(st, dock, []games.Game{minecraft.Game()}, games.Config{
		Bind: cfg.GameBind, FirstPort: cfg.FirstPort, LastPort: cfg.LastPort, MaxMemoryMB: cfg.MaxMemoryMB, Network: "respawn-games",
		Domain: cfg.Domain, JoinPort: cfg.JoinPort, JoinSRV: cfg.JoinSRV, RoutesFile: cfg.RoutesFile,
		BackupDir: filepath.Join(cfg.DataDir, "backups"), BackupEvery: cfg.BackupEvery, BackupKeep: cfg.BackupKeep, Tell: tell,
	})
	defer manager.Close()
	go manager.Run(ctx)

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           server.NewRouter(st, auth, manager, web.Static()),
		ReadHeaderTimeout: 10 * time.Second,
	}
	// Consoles stay open for as long as someone looks at them: end them, or stopping would wait for them
	srv.RegisterOnShutdown(manager.CloseConsoles)
	errs := make(chan error, 1)
	go func() {
		slog.Info("listening", "addr", cfg.Addr, "version", version)
		errs <- srv.ListenAndServe()
	}()

	select {
	case err := <-errs:
		return err
	case <-ctx.Done():
	}

	slog.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
