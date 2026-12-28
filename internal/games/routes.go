package games

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"

	"github.com/Thrashy190/respawn/internal/store"
)

// Route is where the router (respawn router) sends who typed an address.
type Route struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	// Wake means its players can turn it on by trying to join (Manager.Wake).
	Wake bool `json:"wake"`
}

// label is the server's part of its address: survival in survival.play.example.com.
func label(s store.Server) string {
	if name := slug(s.Name); name != "" {
		return name
	}
	return s.ID[:4]
}

// join is what players type, or "" when Respawn does not know.
func (m *Manager) join(k kind, s store.Server) string {
	if s.Address != "" || m.cfg.Domain == "" || !k.edition.Traits().ByName {
		return s.Address
	}
	host := label(s) + "." + m.cfg.Domain
	if m.cfg.JoinPort == 0 || m.cfg.JoinSRV && k.edition.SendsName(s.Version) {
		return host
	}
	return net.JoinHostPort(host, strconv.Itoa(m.cfg.JoinPort))
}

// checkLabel refuses a name whose address another server already has: "My world" and "my-world" would share it.
func (m *Manager) checkLabel(ctx context.Context, k kind, s store.Server) error {
	if m.cfg.Domain == "" || !k.edition.Traits().ByName {
		return nil
	}
	servers, err := m.store.Servers(ctx)
	if err != nil {
		return err
	}
	for _, other := range servers {
		if o, ok := m.kinds[other.Software]; ok && other.ID != s.ID && o.edition.Traits().ByName && s.Name != other.Name && slug(s.Name) != "" && label(other) == slug(s.Name) {
			return Invalid("%s already has the address %s.%s: choose another name", other.Name, label(other), m.cfg.Domain)
		}
	}
	return nil
}

// publishRoutes tells the router which servers there are, through a file it can only read. The router does not depend
// on the panel being on, and someone who broke into it would find nothing else.
func (m *Manager) publishRoutes(ctx context.Context) {
	if m.cfg.Domain == "" {
		return
	}
	m.routes.Lock()
	defer m.routes.Unlock()
	if err := m.writeRoutes(ctx); err != nil {
		slog.Error("the router does not know the last changes", "err", err)
	}
}

func (m *Manager) writeRoutes(ctx context.Context) error {
	servers, err := m.store.Servers(ctx)
	if err != nil {
		return err
	}
	host := m.cfg.Bind.String()
	if m.cfg.Bind.IsUnspecified() {
		host = "127.0.0.1"
	}
	routes := map[string]Route{}
	for _, s := range servers {
		if k, ok := m.kinds[s.Software]; ok && k.edition.Traits().ByName {
			routes[label(s)+"."+m.cfg.Domain] = Route{s.Name, net.JoinHostPort(host, strconv.Itoa(s.Port)), s.Wake}
		}
	}
	data, err := json.MarshalIndent(routes, "", "\t")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(m.cfg.RoutesFile), 0o755); err != nil {
		return err
	}
	// Renamed at the end, so the router never reads half a file
	partial := m.cfg.RoutesFile + ".partial"
	if err := os.WriteFile(partial, data, 0o644); err != nil {
		return fmt.Errorf("write the routes: %w", err)
	}
	return os.Rename(partial, m.cfg.RoutesFile)
}
