package rescue

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const plenty = 1 << 40

func item(t *testing.T, dir, rel, body string) Item {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
	require.NoError(t, os.WriteFile(p, []byte(body), 0o600))
	mod := time.Date(2009, 7, 1, 12, 0, 0, 0, time.UTC)
	require.NoError(t, os.Chtimes(p, mod, mod))
	info, err := os.Stat(p)
	require.NoError(t, err)
	return Item{Source: p, Rel: rel, Size: info.Size(), ModTime: info.ModTime()}
}

func run(t *testing.T, items []Item, dest string) []Outcome {
	t.Helper()
	var out []Outcome
	p := &Progress{}
	require.NoError(t, Run(context.Background(), items, dest, plenty, p, func(_ int, o Outcome) { out = append(out, o) }))
	require.Equal(t, p.Total.Load(), p.Done.Load())
	requireNoLeftovers(t, dest)
	return out
}

func requireNoLeftovers(t *testing.T, dir string) {
	t.Helper()
	require.NoError(t, filepath.WalkDir(dir, func(p string, _ os.DirEntry, err error) error {
		require.False(t, strings.HasSuffix(p, partial), p)
		return err
	}))
}

func TestCopyKeepsFoldersAndDates(t *testing.T) {
	src, dest := t.TempDir(), t.TempDir()
	it := item(t, src, "2009/tatil/IMG 1.jpg", "pixels")
	out := run(t, []Item{it}, dest)
	require.NoError(t, out[0].Err)
	require.Equal(t, filepath.Join(dest, "2009", "tatil", "IMG 1.jpg"), out[0].Path)
	info, err := os.Stat(out[0].Path)
	require.NoError(t, err)
	require.True(t, info.ModTime().Equal(it.ModTime))
	body, err := os.ReadFile(out[0].Path)
	require.NoError(t, err)
	require.Equal(t, "pixels", string(body))
}

func TestNeverOverwrites(t *testing.T) {
	src, dest := t.TempDir(), t.TempDir()
	it := item(t, src, "a.txt", "new one")
	existing := filepath.Join(dest, "a.txt")
	require.NoError(t, os.WriteFile(existing, []byte("precious"), 0o644))

	out := run(t, []Item{it}, dest)
	require.Equal(t, filepath.Join(dest, "a (2).txt"), out[0].Path)
	body, _ := os.ReadFile(existing)
	require.Equal(t, "precious", string(body))

	// Running again finds the finished copy instead of making a third.
	out = run(t, []Item{it}, dest)
	require.Equal(t, filepath.Join(dest, "a (2).txt"), out[0].Path)
	entries, _ := os.ReadDir(dest)
	require.Len(t, entries, 2)
}

func TestOneBadFileDoesNotStopTheRest(t *testing.T) {
	src, dest := t.TempDir(), t.TempDir()
	gone := item(t, src, "gone.txt", "x")
	require.NoError(t, os.Remove(gone.Source))
	changed := item(t, src, "changed.txt", "before")
	require.NoError(t, os.WriteFile(changed.Source, []byte("after!"), 0o600))
	good := item(t, src, "good.txt", "good")

	out := run(t, []Item{gone, changed, good}, dest)
	require.ErrorIs(t, out[0].Err, os.ErrNotExist)
	require.ErrorIs(t, out[1].Err, ErrChanged)
	require.NoError(t, out[2].Err)
	require.NoFileExists(t, filepath.Join(dest, "changed.txt"))
}

func TestStaysInsideDestination(t *testing.T) {
	src, dest := t.TempDir(), t.TempDir()
	it := item(t, src, "a.txt", "a")
	it.Rel = "../../escape.txt"
	out := run(t, []Item{it}, dest)
	require.NoError(t, out[0].Err)
	require.Equal(t, filepath.Join(dest, "escape.txt"), out[0].Path)
}

func TestRefusesWhenSpaceIsShort(t *testing.T) {
	it := item(t, t.TempDir(), "a.txt", "a")
	dest := t.TempDir()
	err := Run(context.Background(), []Item{it}, dest, 1<<20, &Progress{}, func(int, Outcome) {})
	require.ErrorIs(t, err, ErrNoSpace)
	entries, _ := os.ReadDir(dest)
	require.Empty(t, entries)
}

func TestCancelLeavesNothingHalfDone(t *testing.T) {
	src, dest := t.TempDir(), t.TempDir()
	items := []Item{item(t, src, "a.txt", "a"), item(t, src, "b.txt", "b")}
	ctx, cancel := context.WithCancel(context.Background())
	n := 0
	err := Run(ctx, items, dest, plenty, &Progress{}, func(int, Outcome) { n++; cancel() })
	require.ErrorIs(t, err, context.Canceled)
	require.Equal(t, 1, n)
	require.NoFileExists(t, filepath.Join(dest, "b.txt"))
	requireNoLeftovers(t, dest)
}

// The destination already has a folder link that leads back to the drive being
// erased. Following it would "rescue" the file onto that same drive.
func TestDoesNotFollowLinksOutOfTheDestination(t *testing.T) {
	src, dest := t.TempDir(), t.TempDir()
	it := item(t, src, "photos/a.txt", "a")
	if err := os.Symlink(filepath.Join(src, "photos"), filepath.Join(dest, "photos")); err != nil {
		t.Skip(err)
	}
	out := run(t, []Item{it}, dest)
	require.Error(t, out[0].Err)
	entries, _ := os.ReadDir(filepath.Join(src, "photos"))
	require.Len(t, entries, 1)
}
