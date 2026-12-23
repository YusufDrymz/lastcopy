package catalog

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/YusufDrymz/lastcopy/internal/hash"
)

func open(t *testing.T) *Store {
	t.Helper()
	// Spaces, # and non-ASCII all appear in real home folders.
	s, err := Open(filepath.Join(t.TempDir(), "çekmece #1 %41", "catalog.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, s.Close()) })
	return s
}

func TestSaveReplacesOlderScanOfSameDrive(t *testing.T) {
	ctx, s := context.Background(), open(t)
	file := func(p string, size int64) File {
		return File{Path: p, Size: size, ModTime: time.Unix(1, 5), Head: hash.Sum{1}, Sum: hash.Sum{2}}
	}
	d := Drive{Name: "Blue", VolumeID: "uuid-1", Root: ".", Whole: true}
	_, err := s.Save(ctx, d, []File{file("a", 1), file("b", 2)})
	require.NoError(t, err)
	saved, err := s.Save(ctx, d, []File{file("c", 3)})
	require.NoError(t, err)
	_, err = s.Save(ctx, Drive{Name: "Blue photos", VolumeID: "uuid-1", Root: "photos"}, nil)
	require.NoError(t, err)

	drives, err := s.Drives(ctx)
	require.NoError(t, err)
	require.Len(t, drives, 2)
	require.EqualValues(t, 3, saved.Bytes)

	var got []File
	require.NoError(t, s.Files(ctx, saved.ID, func(int64) bool { return true }, func(f File) { got = append(got, f) }))
	require.Len(t, got, 1)
	require.Equal(t, "c", got[0].Path)
	require.Equal(t, hash.Sum{2}, got[0].Sum)
	require.True(t, got[0].ModTime.Equal(time.Unix(1, 5)))
}

func TestForgetRemovesFiles(t *testing.T) {
	ctx, s := context.Background(), open(t)
	d, err := s.Save(ctx, Drive{Name: "x"}, []File{{Path: "a", Size: 1}})
	require.NoError(t, err)
	require.NoError(t, s.Rename(ctx, d.ID, "y"))
	require.NoError(t, s.Forget(ctx, d.ID))
	require.ErrorIs(t, s.Forget(ctx, d.ID), ErrNotFound)
	_, err = s.Drive(ctx, d.ID)
	require.ErrorIs(t, err, ErrNotFound)

	var n int
	require.NoError(t, s.db.QueryRow(`SELECT count(*) FROM files`).Scan(&n))
	require.Zero(t, n)
}

func TestCachedHashOnlyMatchesTheSameFileState(t *testing.T) {
	ctx, s := context.Background(), open(t)
	now := time.Unix(1_700_000_000, 0)
	s.now = func() time.Time { return now }
	k := Key{VolumeID: "v", Path: "p", Size: 10, ModTime: time.Unix(5, 6), Changed: 7}
	require.NoError(t, s.CacheHash(ctx, k, hash.Sum{9}))

	hit := func(k Key) bool {
		sum, ok, err := s.CachedHash(ctx, k)
		require.NoError(t, err)
		if ok {
			require.Equal(t, hash.Sum{9}, sum)
		}
		return ok
	}
	require.True(t, hit(k))
	for name, change := range map[string]func(*Key){
		"size":     func(k *Key) { k.Size++ },
		"mtime":    func(k *Key) { k.ModTime = k.ModTime.Add(1) },
		"ctime":    func(k *Key) { k.Changed++ },
		"no ctime": func(k *Key) { k.Changed = 0 },
		"volume":   func(k *Key) { k.VolumeID = "" },
	} {
		other := k
		change(&other)
		require.False(t, hit(other), name)
	}

	now = now.Add(HashTTL + time.Second)
	require.False(t, hit(k))
	require.NoError(t, s.Prune(ctx))
	now = now.Add(-HashTTL)
	require.False(t, hit(k))
}
