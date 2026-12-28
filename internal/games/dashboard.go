package games

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"syscall"

	"github.com/Thrashy190/respawn/internal/docker"
	"github.com/Thrashy190/respawn/internal/store"
)

// Dashboard is how the machine and the servers on it are doing.
type Dashboard struct {
	Host Host `json:"host"`
	// Usage is what each server that is on uses, by its id.
	Usage map[string]docker.Usage `json:"usage"`
	// Backups are the latest ones of any server.
	Backups []store.RecentBackup `json:"backups"`
}

// Host is the machine Respawn runs on. A number that could not be read is 0.
type Host struct {
	MemoryTotal int64 `json:"memoryTotal"`
	MemoryUsed  int64 `json:"memoryUsed"`
	// Disk is the one the backups are on.
	DiskTotal int64 `json:"diskTotal"`
	DiskUsed  int64 `json:"diskUsed"`
}

func (m *Manager) Dashboard(ctx context.Context) (Dashboard, error) {
	servers, err := m.store.Servers(ctx)
	if err != nil {
		return Dashboard{}, err
	}
	out := Dashboard{Host: m.host(), Usage: map[string]docker.Usage{}}
	if out.Backups, err = m.store.RecentBackups(ctx, 5); err != nil {
		return Dashboard{}, err
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, s := range servers {
		wg.Go(func() {
			// Docker measures for a second: asking for all at once keeps the whole answer at a second
			u, err := m.docker.Usage(ctx, containerName(s.ID))
			if err != nil {
				if !errors.Is(err, docker.ErrNoContainer) && ctx.Err() == nil {
					slog.Warn("measure a server", "id", s.ID, "err", err)
				}
				return
			}
			mu.Lock()
			defer mu.Unlock()
			out.Usage[s.ID] = u
		})
	}
	wg.Wait()
	return out, nil
}

func (m *Manager) host() Host {
	var h Host
	if f, err := os.Open("/proc/meminfo"); err == nil {
		h.MemoryTotal, h.MemoryUsed = readMeminfo(f)
		f.Close()
	}
	// The folder is made by the first backup: until then, ask for the one it will be in
	dir, _ := filepath.Abs(m.cfg.BackupDir)
	for dir != filepath.Dir(dir) {
		if _, err := os.Stat(dir); err == nil {
			break
		}
		dir = filepath.Dir(dir)
	}
	var fs syscall.Statfs_t
	if err := syscall.Statfs(dir, &fs); err == nil {
		block := int64(fs.Bsize)
		h.DiskTotal = int64(fs.Blocks) * block
		h.DiskUsed = h.DiskTotal - int64(fs.Bavail)*block
	}
	return h
}

// readMeminfo reads Linux's /proc/meminfo. What is not available is used: free memory alone leaves out the cache,
// which Linux gives back when a program asks.
func readMeminfo(r io.Reader) (total, used int64) {
	var available int64
	lines := bufio.NewScanner(r)
	for lines.Scan() {
		var key string
		var kb int64
		if n, _ := fmt.Sscan(lines.Text(), &key, &kb); n != 2 {
			continue
		}
		switch key {
		case "MemTotal:":
			total = kb * 1024
		case "MemAvailable:":
			available = kb * 1024
		}
	}
	if total == 0 || available == 0 {
		return 0, 0
	}
	return total, total - available
}
