package catalog

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/YusufDrymz/lastcopy/internal/hash"
)

// Key pins a hash to one state of one file. Any difference is a miss.
type Key struct {
	VolumeID string
	Path     string
	Size     int64
	ModTime  time.Time
	Changed  int64 // status change time, which cannot be set back like ModTime
}

// usable is false when the file system gives too little to notice a change.
func (k Key) usable() bool { return k.VolumeID != "" && k.Changed != 0 }

func (s *Store) CachedHash(ctx context.Context, k Key) (hash.Sum, bool, error) {
	var sum hash.Sum
	if !k.usable() {
		return sum, false, nil
	}
	var size, mtime, changed, readAt int64
	var raw []byte
	err := s.db.QueryRowContext(ctx,
		`SELECT size, mtime, changed, sum, read_at FROM hashes WHERE volume_id = ? AND path = ?`, k.VolumeID, k.Path).
		Scan(&size, &mtime, &changed, &raw, &readAt)
	if errors.Is(err, sql.ErrNoRows) {
		return sum, false, nil
	}
	if err != nil {
		return sum, false, err
	}
	age := s.now().Sub(time.Unix(readAt, 0))
	if size != k.Size || mtime != k.ModTime.UnixNano() || changed != k.Changed ||
		len(raw) != len(sum) || age < 0 || age > HashTTL {
		return sum, false, nil
	}
	copy(sum[:], raw)
	return sum, true, nil
}

func (s *Store) CacheHash(ctx context.Context, k Key, sum hash.Sum) error {
	if !k.usable() {
		return nil
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT OR REPLACE INTO hashes (volume_id, path, size, mtime, changed, sum, read_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		k.VolumeID, k.Path, k.Size, k.ModTime.UnixNano(), k.Changed, sum[:], s.now().Unix())
	return err
}

// Prune drops hashes that are too old to be used again.
func (s *Store) Prune(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM hashes WHERE read_at < ?`, s.now().Add(-HashTTL).Unix())
	return err
}
