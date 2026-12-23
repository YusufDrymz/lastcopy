// Package catalog remembers drives that are not plugged in, and recent hashes
// so an interrupted check does not start from zero.
package catalog

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"

	"github.com/YusufDrymz/lastcopy/internal/hash"
)

// HashTTL bounds how long a hash stands in for reading the file again.
const HashTTL = 7 * 24 * time.Hour

var ErrNotFound = errors.New("drive not found in catalog")

const schema = `
CREATE TABLE IF NOT EXISTS drives (
	id         INTEGER PRIMARY KEY,
	name       TEXT NOT NULL,
	volume_id  TEXT NOT NULL,
	root       TEXT NOT NULL,
	whole      INTEGER NOT NULL,
	files      INTEGER NOT NULL,
	bytes      INTEGER NOT NULL,
	skipped    INTEGER NOT NULL,
	scanned_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS files (
	drive_id INTEGER NOT NULL REFERENCES drives(id) ON DELETE CASCADE,
	path     TEXT NOT NULL,
	size     INTEGER NOT NULL,
	mtime    INTEGER NOT NULL,
	head     BLOB NOT NULL,
	sum      BLOB NOT NULL
);
CREATE INDEX IF NOT EXISTS files_size ON files(size, drive_id);
CREATE INDEX IF NOT EXISTS files_drive ON files(drive_id);
CREATE TABLE IF NOT EXISTS hashes (
	volume_id TEXT NOT NULL,
	path      TEXT NOT NULL,
	size      INTEGER NOT NULL,
	mtime     INTEGER NOT NULL,
	inode     INTEGER NOT NULL,
	sum       BLOB NOT NULL,
	read_at   INTEGER NOT NULL,
	PRIMARY KEY (volume_id, path)
) WITHOUT ROWID;
PRAGMA user_version = 1;
`

type Store struct {
	db  *sql.DB
	now func() time.Time
}

type Drive struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	VolumeID  string    `json:"volumeId"`
	Root      string    `json:"root"`  // folder inside the volume, "." for all of it
	Whole     bool      `json:"whole"` // root is the volume itself
	Files     int       `json:"files"`
	Bytes     int64     `json:"bytes"`
	Skipped   int       `json:"skipped"` // could not be read when the drive was scanned
	ScannedAt time.Time `json:"scannedAt"`
}

type File struct {
	Path    string // relative to the drive's root
	Size    int64
	ModTime time.Time
	Head    hash.Sum
	Sum     hash.Sum
}

// DefaultPath is where the catalog lives unless LASTCOPY_DATA says otherwise.
func DefaultPath() (string, error) {
	dir := os.Getenv("LASTCOPY_DATA")
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(base, "lastcopy")
	}
	return filepath.Join(dir, "catalog.db"), nil
}

func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	q := url.Values{"_pragma": {
		"busy_timeout(10000)", "journal_mode(WAL)", "synchronous(NORMAL)", "foreign_keys(1)",
	}}
	// SQLite wants forward slashes and an escaped path in URIs, also on Windows.
	u := url.URL{Scheme: "file", Opaque: (&url.URL{Path: filepath.ToSlash(path)}).EscapedPath(), RawQuery: q.Encode()}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("open catalog %s: %w", path, err)
	}
	return &Store{db: db, now: time.Now}, nil
}

func (s *Store) Close() error { return s.db.Close() }

const driveCols = `id, name, volume_id, root, whole, files, bytes, skipped, scanned_at`

func scanDrive(row interface{ Scan(...any) error }) (Drive, error) {
	var d Drive
	var at int64
	err := row.Scan(&d.ID, &d.Name, &d.VolumeID, &d.Root, &d.Whole, &d.Files, &d.Bytes, &d.Skipped, &at)
	d.ScannedAt = time.Unix(at, 0)
	return d, err
}

func (s *Store) Drives(ctx context.Context) ([]Drive, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+driveCols+` FROM drives ORDER BY name COLLATE NOCASE, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	drives := []Drive{}
	for rows.Next() {
		d, err := scanDrive(rows)
		if err != nil {
			return nil, err
		}
		drives = append(drives, d)
	}
	return drives, rows.Err()
}

func (s *Store) Drive(ctx context.Context, id int64) (Drive, error) {
	d, err := scanDrive(s.db.QueryRowContext(ctx, `SELECT `+driveCols+` FROM drives WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return d, ErrNotFound
	}
	return d, err
}

// Save stores a scanned drive. An older scan of the same place is replaced in
// the same transaction, so a crash leaves either the old or the new one.
func (s *Store) Save(ctx context.Context, d Drive, files []File) (Drive, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return d, err
	}
	defer tx.Rollback()

	if d.VolumeID != "" {
		if _, err := tx.ExecContext(ctx, `DELETE FROM drives WHERE volume_id = ? AND root = ?`, d.VolumeID, d.Root); err != nil {
			return d, err
		}
	}
	d.Files, d.Bytes = len(files), 0
	for _, f := range files {
		d.Bytes += f.Size
	}
	d.ScannedAt = s.now()
	res, err := tx.ExecContext(ctx,
		`INSERT INTO drives (name, volume_id, root, whole, files, bytes, skipped, scanned_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		d.Name, d.VolumeID, d.Root, d.Whole, d.Files, d.Bytes, d.Skipped, d.ScannedAt.Unix())
	if err != nil {
		return d, err
	}
	if d.ID, err = res.LastInsertId(); err != nil {
		return d, err
	}
	ins, err := tx.PrepareContext(ctx, `INSERT INTO files (drive_id, path, size, mtime, head, sum) VALUES (?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return d, err
	}
	defer ins.Close()
	for _, f := range files {
		if _, err := ins.ExecContext(ctx, d.ID, f.Path, f.Size, f.ModTime.UnixNano(), f.Head[:], f.Sum[:]); err != nil {
			return d, err
		}
	}
	return d, tx.Commit()
}

func (s *Store) Rename(ctx context.Context, id int64, name string) error {
	return s.one(ctx, `UPDATE drives SET name = ? WHERE id = ?`, name, id)
}

func (s *Store) Forget(ctx context.Context, id int64) error {
	return s.one(ctx, `DELETE FROM drives WHERE id = ?`, id)
}

func (s *Store) one(ctx context.Context, q string, args ...any) error {
	res, err := s.db.ExecContext(ctx, q, args...)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	return nil
}

// Files streams the files of a drive whose size keep accepts.
func (s *Store) Files(ctx context.Context, id int64, keep func(int64) bool, visit func(File)) error {
	rows, err := s.db.QueryContext(ctx, `SELECT path, size, mtime, head, sum FROM files WHERE drive_id = ?`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	var head, sum sql.RawBytes
	for rows.Next() {
		var f File
		var mtime int64
		if err := rows.Scan(&f.Path, &f.Size, &mtime, &head, &sum); err != nil {
			return err
		}
		if !keep(f.Size) {
			continue
		}
		if len(head) != len(f.Head) || len(sum) != len(f.Sum) {
			return fmt.Errorf("catalog entry %q is damaged", f.Path)
		}
		f.ModTime = time.Unix(0, mtime)
		copy(f.Head[:], head)
		copy(f.Sum[:], sum)
		visit(f)
	}
	return rows.Err()
}
