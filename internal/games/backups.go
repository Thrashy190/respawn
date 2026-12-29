package games

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Thrashy190/respawn/internal/docker"
	"github.com/Thrashy190/respawn/internal/store"
)

func (m *Manager) backupDir(serverID string) string { return filepath.Join(m.cfg.BackupDir, serverID) }

func (m *Manager) backupPath(b store.Backup) string {
	return filepath.Join(m.backupDir(b.ServerID), b.ID+".tar.gz")
}

func (m *Manager) Backups(ctx context.Context, id string) ([]store.Backup, error) {
	return m.store.Backups(ctx, id)
}

// BackupFile returns a backup and where its file is.
func (m *Manager) BackupFile(ctx context.Context, id, backupID string) (store.Backup, string, error) {
	b, err := m.store.Backup(ctx, id, backupID)
	return b, m.backupPath(b), err
}

func (m *Manager) DeleteBackup(ctx context.Context, id, backupID string) error {
	b, err := m.store.Backup(ctx, id, backupID)
	if err != nil {
		return err
	}
	if err := os.Remove(m.backupPath(b)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return m.store.DeleteBackup(ctx, id, backupID)
}

// CreateBackup copies the server's files. It can be on: people keep playing.
func (m *Manager) CreateBackup(ctx context.Context, id string) error {
	s, err := m.store.Server(ctx, id)
	if err != nil {
		return err
	}
	return m.background(id, "backing up", func(ctx context.Context) error { return m.backup(ctx, s, false) })
}

func (m *Manager) backup(ctx context.Context, s store.Server, automatic bool) error {
	// Read again: a start since the caller read it may have given the container a new name
	s, err := m.store.Server(ctx, s.ID)
	if err != nil {
		return err
	}
	name := s.Container
	c, err := m.docker.Inspect(ctx, name)
	if errors.Is(err, docker.ErrNoContainer) {
		return Invalid("there is nothing to back up until the server starts once")
	}
	if err != nil {
		return err
	}
	k, err := m.kind(s.Software)
	if err != nil {
		return err
	}
	parts := k.edition.Container(s, nil, nil)
	var held Held
	if c.State == "running" {
		// Whatever happens, even Respawn stopping, the game has to save again
		defer m.release(context.WithoutCancel(ctx), s)
		// The game must not write while its files are read, or the copy could have half a change
		if held, err = k.edition.Hold(ctx, shell{m, s.ID}); err != nil {
			return fmt.Errorf("save the world: %w", err)
		}
	}

	b := store.Backup{ID: uuid.NewString(), ServerID: s.ID, Version: s.Version, Automatic: automatic}
	files, err := m.docker.Export(ctx, name, parts.DataDir)
	if err != nil {
		return err
	}
	defer files.Close()
	if b.SizeBytes, err = writeBackup(m.backupPath(b), files, parts.Skip, held); err != nil {
		return fmt.Errorf("write the backup: %w", err)
	}
	if err := m.store.CreateBackup(ctx, b); err != nil {
		_ = os.Remove(m.backupPath(b))
		return err
	}
	return m.forgetOld(ctx, s.ID)
}

// release lets the game save again.
func (m *Manager) release(ctx context.Context, s store.Server) {
	k, err := m.kind(s.Software)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := k.edition.Release(ctx, shell{m, s.ID}); err != nil && !errors.Is(err, ErrNotRunning) {
		slog.Error("the game is not saving its world: restart it", "id", s.ID, "err", err)
	}
}

// writeBackup compresses a tar into path, which appears only once it is complete.
func writeBackup(path string, files io.Reader, skip []string, held Held) (size int64, err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return 0, err
	}
	partial := path + ".partial"
	f, err := os.OpenFile(partial, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, err
	}
	defer os.Remove(partial) // does nothing once it is renamed
	defer f.Close()

	zip, err := gzip.NewWriterLevel(f, gzip.BestSpeed)
	if err != nil {
		return 0, err
	}
	out := tar.NewWriter(zip)
	in := tar.NewReader(files)
	for {
		h, err := in.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return 0, err
		}
		if slices.ContainsFunc(skip, func(p string) bool { return strings.HasPrefix(h.Name, p) }) {
			continue
		}
		if h.Typeflag == tar.TypeReg && held.Sizes != nil {
			size, ok := held.Sizes[h.Name]
			switch {
			case ok && size < h.Size:
				h.Size = size
			case !ok && strings.HasPrefix(h.Name, held.Folder):
				continue
			}
		}
		if err := out.WriteHeader(h); err != nil {
			return 0, err
		}
		if _, err := io.CopyN(out, in, h.Size); err != nil {
			return 0, err
		}
	}
	if err := errors.Join(out.Close(), zip.Close(), f.Sync()); err != nil {
		return 0, err
	}
	info, err := f.Stat()
	if err != nil {
		return 0, err
	}
	return info.Size(), os.Rename(partial, path)
}

// forgetOld deletes the oldest automatic backups. The ones someone asked for stay until they delete them.
func (m *Manager) forgetOld(ctx context.Context, id string) error {
	list, err := m.store.Backups(ctx, id)
	if err != nil {
		return err
	}
	kept := 0
	for _, b := range list { // newest first
		if !b.Automatic {
			continue
		}
		if kept++; kept > m.cfg.BackupKeep {
			if err := m.DeleteBackup(ctx, id, b.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

// Restore takes the server back to a backup. What it has now is backed up first, so this can be undone too.
func (m *Manager) Restore(ctx context.Context, id, backupID string) error {
	b, err := m.store.Backup(ctx, id, backupID)
	if err != nil {
		return err
	}
	if _, err := os.Stat(m.backupPath(b)); err != nil {
		return Invalid("the backup's file is missing")
	}
	return m.background(id, "restoring", func(ctx context.Context) error { return m.restore(ctx, id, b) })
}

func (m *Manager) restore(ctx context.Context, id string, b store.Backup) error {
	s, err := m.store.Server(ctx, id)
	if err != nil {
		return err
	}
	name := s.Container
	c, err := m.docker.Inspect(ctx, name)
	if err != nil && !errors.Is(err, docker.ErrNoContainer) {
		return err
	}
	wasOn := c.State == "running"
	// Opened before the backup below, which may be the one that pushes this file out
	f, err := os.Open(m.backupPath(b))
	if err != nil {
		return err
	}
	defer f.Close()
	if err := m.halt(ctx, name); err != nil {
		return err
	}
	if c.State != "" {
		if err := m.backup(ctx, s, true); err != nil {
			return fmt.Errorf("back up what there is now: %w", err)
		}
	}

	// Unpacked in a new volume: the world of now is not touched until everything else worked
	old := s.Volume
	s.Volume, s.Version = "respawn-"+id+"-"+strings.ToLower(rand.Text()[:8]), b.Version
	if err := m.unpack(ctx, s, f); err != nil {
		cleanup := context.WithoutCancel(ctx)
		return errors.Join(fmt.Errorf("unpack the backup: %w", err), m.docker.Remove(cleanup, name), m.docker.RemoveVolume(cleanup, s.Volume))
	}
	if s, err = m.store.Restored(ctx, id, s.Volume, s.Version); err != nil {
		return err
	}
	if err := m.docker.RemoveVolume(ctx, old); err != nil {
		slog.Warn("the volume from before a restore is still there", "volume", old, "err", err)
	}
	if wasOn {
		return m.run(ctx, s)
	}
	return nil
}

// unpack makes the server's container on its new volume and puts a backup in it.
func (m *Manager) unpack(ctx context.Context, s store.Server, f io.Reader) error {
	zip, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	spec, err := m.spec(ctx, s)
	if err != nil {
		return err
	}
	if err := m.docker.EnsureImage(ctx, spec.Image); err != nil {
		return err
	}
	if err := m.docker.EnsureNetwork(ctx, spec.Network); err != nil {
		return err
	}
	if err := m.docker.CreateVolume(ctx, s.Volume, s.ID); err != nil {
		return err
	}
	if err := m.docker.Remove(ctx, spec.Name); err != nil {
		return err
	}
	if err := m.docker.Create(ctx, spec); err != nil {
		return err
	}
	return m.docker.Import(ctx, spec.Name, "/", zip)
}

// Run tells the router what there is and makes the automatic backups until ctx ends.
func (m *Manager) Run(ctx context.Context) {
	m.publishRoutes(ctx)
	go m.watchIdle(ctx)
	if m.cfg.Tell != nil {
		go m.watchCrashes(ctx)
	}
	// A Respawn killed in the middle of a backup left the game without saving
	if servers, err := m.store.Servers(ctx); err == nil {
		for _, s := range servers {
			m.release(ctx, s)
		}
	}
	if m.cfg.BackupEvery == 0 {
		return
	}
	tick := time.NewTicker(10 * time.Minute)
	defer tick.Stop()
	for {
		m.backUpDue(ctx)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (m *Manager) backUpDue(ctx context.Context) {
	servers, err := m.store.Servers(ctx)
	if err != nil {
		slog.Error("automatic backups", "err", err)
		return
	}
	for _, s := range servers {
		c, err := m.docker.Inspect(ctx, s.Container)
		if err != nil || c.State != "running" || c.Health != "healthy" {
			continue // off since its last backup, or not ready
		}
		list, err := m.store.Backups(ctx, s.ID)
		if err != nil {
			slog.Error("automatic backups", "err", err)
			continue
		}
		if len(list) > 0 && time.Since(list[0].CreatedAt) < m.cfg.BackupEvery {
			continue
		}
		if err := m.background(s.ID, "backing up", func(ctx context.Context) error { return m.backup(ctx, s, true) }); err != nil {
			slog.Info("automatic backup left for later", "id", s.ID, "err", err)
		}
	}
}
