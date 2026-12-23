package scan

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

func write(t *testing.T, root, rel, body string) string {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
	require.NoError(t, os.WriteFile(p, []byte(body), 0o644))
	return p
}

// appleDouble builds what macOS stores next to a file on an exFAT drive.
func appleDouble(fork uint32) string {
	b := binary.BigEndian.AppendUint32(nil, 0x00051607)
	b = append(b, make([]byte, 20)...)
	b = binary.BigEndian.AppendUint16(b, 2)
	for _, e := range [][3]uint32{{9, 50, 32}, {2, 82, fork}} {
		for _, v := range e {
			b = binary.BigEndian.AppendUint32(b, v)
		}
	}
	return string(append(b, make([]byte, 32+fork)...))
}

func rels(res *Result) []string {
	out := []string{}
	for _, f := range res.Files {
		out = append(out, f.Rel)
	}
	return out
}

func TestWalkListsFilesAndSkipsBookkeeping(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a.txt", "a")
	write(t, root, "photos/2009/img.jpg", "jpg")
	write(t, root, ".DS_Store", "x")
	write(t, root, "photos/Thumbs.db", "x")
	write(t, root, ".Trashes/501/old.txt", "deleted")
	write(t, root, "copied/.Trashes/keep.txt", "somebody copied this here")
	write(t, root, "._a.txt", appleDouble(blankFork))
	write(t, root, "empty", "")
	write(t, root, "._empty", appleDouble(blankFork))
	write(t, root, "logo", "pixels")
	write(t, root, "._logo", appleDouble(5000))
	write(t, root, "font", "")
	write(t, root, "._font", appleDouble(5000))
	write(t, root, "._orphan.txt", appleDouble(blankFork))
	write(t, root, "._notes", "a real file that happens to start with a dot and underscore")

	res, err := Walk(context.Background(), root, Options{Volume: true})
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"a.txt", "photos/2009/img.jpg", "copied/.Trashes/keep.txt", "._notes", "._orphan.txt",
		"empty", "logo", "font", "._font"}, rels(res))
	require.Equal(t, map[string]int{".DS_Store": 1, "Thumbs.db": 1, Trash: 1, "._*": 3}, res.Ignored)
	require.Equal(t, 1, res.Forks)
	require.Empty(t, res.Issues)
}

// A folder is not a volume: what looks like the system's own is the user's.
func TestWalkFolderKeepsSystemLookingNames(t *testing.T) {
	root := t.TempDir()
	write(t, root, ".Trashes/a.jpg", "a")
	write(t, root, "System Volume Information/b.jpg", "b")
	res, err := Walk(context.Background(), root, Options{})
	require.NoError(t, err)
	require.Len(t, res.Files, 2)
}

func TestWalkSkipsTrashForPlaces(t *testing.T) {
	root := t.TempDir()
	write(t, root, ".Trash/a.jpg", "a")
	write(t, root, "me/.local/share/Trash/files/b.jpg", "b")
	write(t, root, "disk/.Trash-1000/files/c.jpg", "c")
	write(t, root, "Trash/kept.jpg", "somebody's folder")
	write(t, root, ".Trash/.DS_Store", "x")
	res, err := Walk(context.Background(), root, Options{SkipTrash: true})
	require.NoError(t, err)
	require.Equal(t, []string{"Trash/kept.jpg"}, rels(res))
	require.Equal(t, 3, res.Ignored[Trash])
}

func TestWalkDoesNotFollowSymlinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a privilege on Windows")
	}
	root, outside := t.TempDir(), t.TempDir()
	write(t, outside, "secret.txt", "x")
	require.NoError(t, os.Symlink(outside, filepath.Join(root, "dir")))
	require.NoError(t, os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(root, "file")))

	res, err := Walk(context.Background(), root, Options{})
	require.NoError(t, err)
	require.Empty(t, res.Files)
	require.Equal(t, 2, res.Links)
}

func TestWalkReportsUnreadableFolders(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("permissions are not enforced here")
	}
	root := t.TempDir()
	locked := filepath.Dir(write(t, root, "locked/a.txt", "a"))
	require.NoError(t, os.Chmod(locked, 0))
	t.Cleanup(func() { os.Chmod(locked, 0o755) })

	res, err := Walk(context.Background(), root, Options{})
	require.NoError(t, err)
	require.Len(t, res.Issues, 1)
	require.Equal(t, Unreadable, res.Issues[0].Reason)
	require.Equal(t, "permission denied", res.Issues[0].Detail)
}

func TestWalkExcludesByIdentity(t *testing.T) {
	root := t.TempDir()
	write(t, root, "keep/a.txt", "a")
	write(t, root, "old/b.txt", "b")
	info, err := os.Stat(filepath.Join(root, "old"))
	require.NoError(t, err)

	res, err := Walk(context.Background(), root, Options{Exclude: info})
	require.NoError(t, err)
	require.Equal(t, []string{"keep/a.txt"}, rels(res))
}

func TestWalkStopsWhenCancelled(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a.txt", "a")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := Walk(ctx, root, Options{})
	require.ErrorIs(t, err, context.Canceled)
}

func TestWithin(t *testing.T) {
	root := t.TempDir()
	write(t, root, "drive/sub/a.txt", "a")
	write(t, root, "drive2/a.txt", "a")
	drive, err := os.Stat(filepath.Join(root, "drive"))
	require.NoError(t, err)

	require.True(t, Within(filepath.Join(root, "drive"), drive))
	require.True(t, Within(filepath.Join(root, "drive", "sub"), drive))
	require.False(t, Within(filepath.Join(root, "drive2"), drive))
	require.False(t, Within(root, drive))
}
