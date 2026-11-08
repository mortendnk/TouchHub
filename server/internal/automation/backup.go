package automation

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/mortendnk/touchhub/server/internal/store"
)

// Backups writes tar.gz archives of the data directory: a consistent copy
// of the SQLite database (VACUUM INTO), the device backups and the cloud
// mirror. Archives live in <data_dir>/system-backups.
type Backups struct {
	Store   *store.Store
	DataDir string
	Keep    int // archives to keep, default 7
	Log     *slog.Logger
}

// Dir is where archives are stored.
func (b *Backups) Dir() string { return filepath.Join(b.DataDir, "system-backups") }

// Create writes a new archive and returns its path.
func (b *Backups) Create(ctx context.Context) (string, error) {
	if err := os.MkdirAll(b.Dir(), 0o750); err != nil {
		return "", err
	}

	stamp := time.Now().UTC().Format("20060102T150405Z")
	dbCopy := filepath.Join(b.Dir(), "touchhub-"+stamp+".db")

	if _, err := b.Store.DB.ExecContext(ctx, "VACUUM INTO ?", dbCopy); err != nil {
		return "", fmt.Errorf("snapshot database: %w", err)
	}
	defer os.Remove(dbCopy)

	path := filepath.Join(b.Dir(), "touchhub-"+stamp+".tar.gz")

	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640)
	if err != nil {
		return "", err
	}

	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)

	err = addFile(tw, dbCopy, "touchhub.db")
	for _, dir := range []string{"backups", "cloud"} {
		if err == nil {
			err = addTree(tw, filepath.Join(b.DataDir, dir), dir)
		}
	}

	for _, c := range []io.Closer{tw, gz, f} {
		if cerr := c.Close(); err == nil {
			err = cerr
		}
	}

	if err != nil {
		_ = os.Remove(path)
		return "", err
	}

	b.prune()

	return path, nil
}

func addFile(tw *tar.Writer, src, name string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()

	fi, err := f.Stat()
	if err != nil {
		return err
	}

	hdr, err := tar.FileInfoHeader(fi, "")
	if err != nil {
		return err
	}

	hdr.Name = name
	if err := tw.WriteHeader(hdr); err != nil {
		return err
	}

	_, err = io.Copy(tw, f)

	return err
}

func addTree(tw *tar.Writer, root, prefix string) error {
	if _, err := os.Stat(root); errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	return filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}

		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}

		return addFile(tw, p, filepath.ToSlash(filepath.Join(prefix, rel)))
	})
}

// List returns archive names, newest first.
func (b *Backups) List() []string {
	entries, _ := os.ReadDir(b.Dir())

	var out []string

	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tar.gz") {
			out = append(out, e.Name())
		}
	}

	sort.Sort(sort.Reverse(sort.StringSlice(out)))

	return out
}

func (b *Backups) prune() {
	keep := b.Keep
	if keep <= 0 {
		keep = 7
	}

	for i, name := range b.List() {
		if i >= keep {
			_ = os.Remove(filepath.Join(b.Dir(), name))
		}
	}
}

// Nightly creates an archive every night at 03:30 (server time zone).
func (b *Backups) Nightly(ctx context.Context, loc *time.Location) {
	if loc == nil {
		loc = time.Local
	}

	for {
		now := time.Now().In(loc)
		next := time.Date(now.Year(), now.Month(), now.Day(), 3, 30, 0, 0, loc)

		if !next.After(now) {
			next = next.AddDate(0, 0, 1)
		}

		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Until(next)):
		}

		if path, err := b.Create(ctx); err != nil {
			b.logf("nightly backup failed", "err", err)
		} else {
			b.logf("nightly backup written", "path", path)
		}
	}
}

func (b *Backups) logf(msg string, args ...any) {
	if b.Log != nil {
		b.Log.Info(msg, args...)
	}
}

// Restore unpacks an archive into dataDir. touchhubd must be stopped. The
// current database is kept as touchhub.db.before-restore.
func Restore(archive, dataDir string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer func() { _ = gz.Close() }()

	db := filepath.Join(dataDir, "touchhub.db")
	if _, err := os.Stat(db); err == nil {
		if err := os.Rename(db, db+".before-restore"); err != nil {
			return err
		}
	}

	// Stale WAL files must not be replayed onto the restored database.
	_ = os.Remove(db + "-wal")
	_ = os.Remove(db + "-shm")

	tr := tar.NewReader(gz)

	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}

		if err != nil {
			return err
		}

		name := filepath.Clean(filepath.FromSlash(hdr.Name))
		if strings.HasPrefix(name, "..") || filepath.IsAbs(name) {
			return fmt.Errorf("unsafe path in archive: %s", hdr.Name)
		}

		dst := filepath.Join(dataDir, name)
		if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
			return err
		}

		out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o640)
		if err != nil {
			return err
		}

		_, err = io.Copy(out, io.LimitReader(tr, 2<<30))
		if cerr := out.Close(); err == nil {
			err = cerr
		}

		if err != nil {
			return err
		}
	}
}
