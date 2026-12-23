package check

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/YusufDrymz/lastcopy/internal/rescue"
	"github.com/YusufDrymz/lastcopy/internal/scan"
)

// Anything Judge does not understand must count against Safe.
func TestJudgeFailsClosed(t *testing.T) {
	good := File{Status: Copied, Size: 1, Copy: &Copy{Place: 0}}
	for name, f := range map[string]File{
		"no status":         {Size: 1},
		"unknown status":    {Size: 1, Status: "fine, trust me"},
		"copy nowhere":      {Size: 1, Status: Copied},
		"place too high":    {Size: 1, Status: Copied, Copy: &Copy{Place: 7}},
		"place negative":    {Size: 1, Status: Copied, Copy: &Copy{Place: -1}},
		"empty with a size": {Size: 1, Status: Empty},
	} {
		res := &Result{Places: []Place{{Name: "Mac"}}, Files: []File{good, f}}
		res.Judge()
		require.Equal(t, Incomplete, res.Verdict, name)
	}
	res := &Result{Places: []Place{{Name: "Mac"}}, Files: []File{good}}
	res.Judge()
	require.Equal(t, Safe, res.Verdict)
	res.Issues = []scan.Issue{{Path: "x"}}
	res.Judge()
	require.Equal(t, Incomplete, res.Verdict)
}

func TestTrashIsNoBackup(t *testing.T) {
	w := newWorld(t)
	old, mac := w.drive("Old", "disk4"), w.drive("Mac", "disk0")
	w.write(old, "a.txt", []byte("a"))
	w.write(mac, "home/.Trash/a.txt", []byte("a"))
	require.Equal(t, NotSafe, w.run(Request{Source: old, Places: []string{filepath.Join(mac, "home")}}).Verdict)
	require.Equal(t, NotSafe, w.run(Request{Source: old, Places: []string{mac}}).Verdict)
}

func (w *world) look(res *Result) *Result {
	w.t.Helper()
	a, err := w.engine.look(context.Background(), res)
	require.NoError(w.t, err)
	res.apply(a)
	res.Judge()
	return res
}

func TestLastLookNoticesChanges(t *testing.T) {
	for name, tt := range map[string]struct {
		change func(w *world, old, mac string)
		want   Verdict
	}{
		"nothing": {func(*world, string, string) {}, Safe},
		"new file on the drive": {func(w *world, old, _ string) {
			w.write(old, "new.jpg", []byte("just imported"))
		}, Incomplete},
		"file edited on the drive": {func(w *world, old, _ string) {
			w.write(old, "a.txt", []byte("edited"))
		}, Incomplete},
		"copy deleted": {func(w *world, _, mac string) {
			require.NoError(w.t, os.Remove(filepath.Join(mac, "a.txt")))
		}, Incomplete},
		"copy edited": {func(w *world, _, mac string) {
			w.write(mac, "a.txt", []byte("other"))
		}, Incomplete},
		"other drive at the same place": {func(w *world, _, _ string) {
			w.volume("Mac").ID = "somebody else"
		}, Incomplete},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			old, mac := w.drive("Old", "disk4"), w.drive("Mac", "disk0")
			w.write(old, "a.txt", []byte("a"))
			w.write(mac, "a.txt", []byte("a"))
			res := w.run(Request{Source: old, Places: []string{mac}})
			require.Equal(t, Safe, res.Verdict)
			tt.change(w, old, mac)
			require.Equal(t, tt.want, w.look(res).Verdict)
		})
	}
}

// The check was hours ago and the backup has been cleaned up since. Rescuing
// the last missing file must not turn that old result into Safe.
func TestRescueDoesNotTrustAnOldResult(t *testing.T) {
	w := newWorld(t)
	old, mac, blue := w.drive("Old", "disk4"), w.drive("Mac", "disk0"), w.drive("Blue", "disk5")
	w.write(old, "x.txt", []byte("x"))
	w.write(old, "y.txt", []byte("yy"))
	backup := w.write(blue, "x.txt", []byte("x"))
	res := w.run(Request{Source: old, Places: []string{blue}})
	require.NoError(t, os.Remove(backup))

	var missing []int
	for i, f := range res.Files {
		if f.Status == OnlyHere {
			missing = append(missing, i)
		}
	}
	out, err := w.engine.Rescue(context.Background(), res, missing, mac, &rescue.Progress{})
	require.NoError(t, err)
	res.ApplyRescue(out)
	require.Equal(t, Incomplete, res.Verdict)
	require.Equal(t, Unverified, statusOf(t, res, "x.txt"))
	require.Equal(t, Copied, statusOf(t, res, "y.txt"))
}

func TestRescueFolderThatLeadsBackToTheDrive(t *testing.T) {
	w := newWorld(t)
	old, mac := w.drive("Old", "disk4"), w.drive("Mac", "disk0")
	w.write(old, "a.txt", []byte("a"))
	w.write(old, "sub/b.txt", []byte("bb"))
	w.write(mac, "x", []byte("xxx"))
	if err := os.Symlink(filepath.Join(old, "sub"), filepath.Join(mac, "Old (rescued)")); err != nil {
		t.Skip(err)
	}
	res := w.run(Request{Source: old, Places: []string{mac}})
	_, err := w.engine.Rescue(context.Background(), res, []int{0}, mac, &rescue.Progress{})
	var de *DestinationError
	require.ErrorAs(t, err, &de)
	require.Equal(t, InsideSource, de.Rejection.Reason)
}

// Somebody edits the backup and puts the old modification time back.
func TestCacheIsNotFooledByRestoredTimes(t *testing.T) {
	w := newWorld(t)
	old, mac := w.drive("Old", "disk4"), w.drive("Mac", "disk0")
	w.write(old, "a.bin", random(1, big))
	p := w.write(mac, "a.bin", random(1, big))
	require.Equal(t, Safe, w.run(Request{Source: old, Places: []string{mac}}).Verdict)
	again := w.run(Request{Source: old, Places: []string{mac}})
	require.Equal(t, Safe, again.Verdict)

	info, err := os.Stat(p)
	require.NoError(t, err)
	time.Sleep(20 * time.Millisecond)
	damaged := random(1, big)
	damaged[big-1] ^= 1
	require.NoError(t, os.WriteFile(p, damaged, 0o644))
	require.NoError(t, os.Chtimes(p, time.Now(), info.ModTime()))
	require.Equal(t, NotSafe, w.run(Request{Source: old, Places: []string{mac}}).Verdict)
}

// A zip entry that claims to be as long as the photo but goes on after it.
func TestZipEntryLongerThanItClaims(t *testing.T) {
	w := newWorld(t)
	old, mac := w.drive("Old", "disk4"), w.drive("Mac", "disk0")
	photo := random(1, 2000)
	w.write(old, "a.jpg", photo)
	longer := append(append([]byte(nil), photo...), "surprise"...)

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	raw, err := zw.CreateRaw(&zip.FileHeader{
		Name: "a.jpg", Method: zip.Store, UncompressedSize64: 2000, CompressedSize64: uint64(len(longer)),
	})
	require.NoError(t, err)
	_, err = raw.Write(longer)
	require.NoError(t, err)
	require.NoError(t, zw.Close())
	w.write(mac, "takeout.zip", buf.Bytes())

	res := w.run(Request{Source: old, Places: []string{mac}})
	require.Equal(t, NotSafe, res.Verdict)
}

func TestPartialMountIsAFolderNotADrive(t *testing.T) {
	w := newWorld(t)
	old := w.drive("Old", "disk4")
	w.volume("Old").Partial = true
	target, _, err := w.engine.target(old)
	require.NoError(t, err)
	require.False(t, target.Whole)
}
