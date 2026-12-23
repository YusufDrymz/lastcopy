package check

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/YusufDrymz/lastcopy/internal/hash"
)

func TestSafeWhenEverythingExistsElsewhere(t *testing.T) {
	w := newWorld(t)
	old, mac := w.drive("Old", "disk4"), w.drive("Mac", "disk0")
	w.write(old, "a/photo.jpg", random(1, big))
	w.write(old, "note.txt", []byte("hello"))
	w.write(old, "empty.txt", nil)
	w.write(mac, "Pictures/renamed.jpeg", random(1, big))
	w.write(mac, "somewhere/else.md", []byte("hello"))

	res := w.run(Request{Source: old, Places: []string{mac}})
	require.Equal(t, Safe, res.Verdict)
	require.Equal(t, []string{"empty"}, codes(res))
	require.Equal(t, Empty, statusOf(t, res, "empty.txt"))
	f := fileOf(t, res, "a/photo.jpg")
	require.Equal(t, Copied, f.Status)
	require.Equal(t, filepath.Join(mac, "Pictures", "renamed.jpeg"), f.Copy.Path)
	require.Equal(t, Count{Files: 2, Bytes: big + 5}, res.Counts[Copied])
}

func TestOnlyFullContentCounts(t *testing.T) {
	w := newWorld(t)
	old, mac := w.drive("Old", "disk4"), w.drive("Mac", "disk0")

	lastByte := random(1, big)
	w.write(old, "last-byte.bin", lastByte)
	lastByte = append([]byte(nil), lastByte...)
	lastByte[big-1] ^= 1
	w.write(mac, "last-byte.bin", lastByte)

	w.write(old, "same-size.bin", random(2, 500))
	w.write(mac, "same-size.bin", random(3, 500))
	w.write(old, "name-only.txt", []byte("long version"))
	w.write(mac, "name-only.txt", []byte("short"))

	res := w.run(Request{Source: old, Places: []string{mac}})
	require.Equal(t, NotSafe, res.Verdict)
	for _, f := range res.Files {
		require.Equal(t, OnlyHere, f.Status, f.Rel)
		require.Nil(t, f.Copy)
	}
}

// Several files share size and first bytes; only some have a real twin.
func TestLookalikesAreSortedOutOneByOne(t *testing.T) {
	w := newWorld(t)
	old, mac := w.drive("Old", "disk4"), w.drive("Mac", "disk0")
	variant := func(n byte) []byte {
		b := random(1, big)
		b[big-1] = n
		return b
	}
	for n := range byte(5) {
		w.write(old, "f"+string('0'+n), variant(n))
	}
	w.write(mac, "x", variant(3))
	w.write(mac, "y", variant(9))
	w.write(mac, "z", variant(1))

	res := w.run(Request{Source: old, Places: []string{mac}})
	want := map[string]Status{"f0": OnlyHere, "f1": Copied, "f2": OnlyHere, "f3": Copied, "f4": OnlyHere}
	for rel, status := range want {
		require.Equal(t, status, statusOf(t, res, rel), rel)
	}
	require.Equal(t, filepath.Join(mac, "x"), fileOf(t, res, "f3").Copy.Path)
}

func TestCopiesOnTheSamePhysicalDisk(t *testing.T) {
	w := newWorld(t)
	old, twin := w.drive("Old", "disk4"), w.drive("Twin partition", "disk4")
	w.write(old, "docs/a.txt", []byte("a"))
	w.write(twin, "a.txt", []byte("a"))

	// Erasing the drive would take the other partition with it.
	_, err := w.engine.Run(context.Background(), Request{Source: old, Places: []string{twin}}, &Progress{})
	require.ErrorIs(t, err, ErrNoPlaces)
	_, places, rejected, err := w.engine.Preview(context.Background(), Request{Source: old, Places: []string{twin}})
	require.NoError(t, err)
	require.Empty(t, places)
	require.Equal(t, OnSameDisk, rejected[0].Reason)

	// Deleting one folder would not, but it is worth a mention.
	res := w.run(Request{Source: filepath.Join(old, "docs"), Places: []string{twin}})
	require.Equal(t, Safe, res.Verdict)
	require.Equal(t, []string{"same_disk"}, codes(res))
}

func TestUnknownHardwareIsNeverSafe(t *testing.T) {
	w := newWorld(t)
	old, other := w.drive("Old", "disk4"), w.drive("Mystery", "")
	w.write(old, "a.txt", []byte("a"))
	w.write(other, "a.txt", []byte("a"))

	res := w.run(Request{Source: old, Places: []string{other}})
	require.Equal(t, Likely, res.Verdict)
	require.Equal(t, []string{"unsure_disk"}, codes(res))
}

func TestPlaceInsideSourceIsRejected(t *testing.T) {
	w := newWorld(t)
	old, mac := w.drive("Old", "disk4"), w.drive("Mac", "disk0")
	w.write(old, "a.txt", []byte("a"))
	w.write(old, "backup/a.txt", []byte("a"))
	w.write(mac, "other.txt", []byte("zz"))

	res := w.run(Request{Source: old, Places: []string{filepath.Join(old, "backup"), mac}})
	require.Equal(t, NotSafe, res.Verdict)
	require.Len(t, res.Rejected, 1)
	require.Equal(t, InsideSource, res.Rejected[0].Reason)
}

// The place contains the folder being checked, as in "is this folder anywhere
// else in my home". Its own files must not vouch for themselves.
func TestSourceInsidePlaceIsLeftOut(t *testing.T) {
	w := newWorld(t)
	mac := w.drive("Mac", "disk0")
	w.write(mac, "home/old/a.txt", []byte("only in old"))
	w.write(mac, "home/old/b.txt", []byte("in both"))
	w.write(mac, "home/docs/b.txt", []byte("in both"))

	res := w.run(Request{Source: filepath.Join(mac, "home", "old"), Places: []string{filepath.Join(mac, "home")}})
	require.Equal(t, OnlyHere, statusOf(t, res, "a.txt"))
	require.Equal(t, Copied, statusOf(t, res, "b.txt"))
}

func TestHardLinkIsNotACopy(t *testing.T) {
	w := newWorld(t)
	mac := w.drive("Mac", "disk0")
	src := w.write(mac, "old/a.bin", random(1, big))
	require.NoError(t, os.MkdirAll(filepath.Join(mac, "docs"), 0o755))
	require.NoError(t, os.Link(src, filepath.Join(mac, "docs", "a.bin")))

	res := w.run(Request{Source: filepath.Join(mac, "old"), Places: []string{filepath.Join(mac, "docs")}})
	require.Equal(t, OnlyHere, statusOf(t, res, "a.bin"))

	w.write(mac, "docs/real.bin", random(1, big))
	res = w.run(Request{Source: filepath.Join(mac, "old"), Places: []string{filepath.Join(mac, "docs")}})
	require.Equal(t, Copied, statusOf(t, res, "a.bin"))
}

func TestSymlinkInPlaceIsNotACopy(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a privilege on Windows")
	}
	w := newWorld(t)
	old, mac := w.drive("Old", "disk4"), w.drive("Mac", "disk0")
	src := w.write(old, "a.txt", []byte("a"))
	w.write(mac, "unrelated", []byte("b"))
	require.NoError(t, os.Symlink(src, filepath.Join(mac, "a.txt")))
	require.NoError(t, os.Symlink(old, filepath.Join(mac, "old-drive")))

	res := w.run(Request{Source: old, Places: []string{mac}})
	require.Equal(t, NotSafe, res.Verdict)
}

func TestUnreadableFilesBlockSafe(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("permissions are not enforced here")
	}
	w := newWorld(t)
	old, mac := w.drive("Old", "disk4"), w.drive("Mac", "disk0")
	locked := w.write(old, "locked.bin", random(1, big))
	w.write(old, "fine.txt", []byte("fine"))
	w.write(mac, "locked.bin", random(1, big))
	w.write(mac, "fine.txt", []byte("fine"))
	require.NoError(t, os.Chmod(locked, 0))

	res := w.run(Request{Source: old, Places: []string{mac}})
	require.Equal(t, Incomplete, res.Verdict)
	f := fileOf(t, res, "locked.bin")
	require.Equal(t, Unverified, f.Status)
	require.Equal(t, "permission denied", f.Detail)

	folder := filepath.Dir(w.write(old, "private/x.txt", []byte("x")))
	require.NoError(t, os.Chmod(locked, 0o644))
	require.NoError(t, os.Chmod(folder, 0))
	t.Cleanup(func() { os.Chmod(folder, 0o755) })
	res = w.run(Request{Source: old, Places: []string{mac}})
	require.Equal(t, Incomplete, res.Verdict)
	require.Equal(t, []string{"not_examined"}, codes(res))
}

func TestFileChangingDuringTheCheck(t *testing.T) {
	w := newWorld(t)
	old := w.drive("Old", "disk4")
	p := w.write(old, "a.bin", random(1, big))
	info, err := os.Stat(p)
	require.NoError(t, err)
	c := &content{disk: newDisk(*w.volume("Old")), path: p, size: info.Size(), mod: info.ModTime()}

	require.NoError(t, os.Chtimes(p, time.Now(), info.ModTime().Add(time.Minute)))
	_, err = w.engine.full(context.Background(), c, &Progress{})
	require.ErrorIs(t, err, hash.ErrChanged)
	_, err = c.head(context.Background())
	require.ErrorIs(t, err, hash.ErrChanged)
}

func TestQuickModeNeverSaysSafe(t *testing.T) {
	w := newWorld(t)
	old, mac := w.drive("Old", "disk4"), w.drive("Mac", "disk0")
	data := random(1, big)
	w.write(old, "a.bin", data)
	data = append([]byte(nil), data...)
	data[big-1] ^= 1
	w.write(mac, "a.bin", data)

	res := w.run(Request{Source: old, Places: []string{mac}, Quick: true})
	require.Equal(t, Likely, res.Verdict)
	require.Equal(t, LikelyCopy, statusOf(t, res, "a.bin"))
	require.Equal(t, NotSafe, w.run(Request{Source: old, Places: []string{mac}}).Verdict)
}

func TestSystemDriveIsRefused(t *testing.T) {
	w := newWorld(t)
	sys := w.drive("Mac", "disk0")
	w.volume("Mac").System = true
	_, err := w.engine.Run(context.Background(), Request{Source: sys, Places: []string{sys}}, &Progress{})
	require.ErrorIs(t, err, ErrSystemDrive)
}

func TestNothingToLose(t *testing.T) {
	w := newWorld(t)
	old, mac := w.drive("Old", "disk4"), w.drive("Mac", "disk0")
	w.write(old, ".Trashes/501/a.txt", []byte("a"))
	w.write(mac, "a", []byte("a"))
	res := w.run(Request{Source: old, Places: []string{mac}})
	require.Equal(t, Nothing, res.Verdict)
	require.Equal(t, []string{"trash"}, codes(res))
}

func TestSecondRunReusesHashes(t *testing.T) {
	w := newWorld(t)
	old, mac := w.drive("Old", "disk4"), w.drive("Mac", "disk0")
	p := w.write(old, "a.bin", random(1, big))
	w.write(mac, "a.bin", random(1, big))
	w.run(Request{Source: old, Places: []string{mac}})

	// Same size and time, different tail: a cache keyed too loosely would miss it.
	info, err := os.Stat(p)
	require.NoError(t, err)
	changed := random(1, big)
	changed[big-1] ^= 1
	require.NoError(t, os.WriteFile(p, changed, 0o644))
	require.NoError(t, os.Chtimes(p, time.Now(), info.ModTime().Add(time.Second)))
	require.Equal(t, NotSafe, w.run(Request{Source: old, Places: []string{mac}}).Verdict)
}
