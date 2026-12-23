package archive

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestKindOf(t *testing.T) {
	for name, want := range map[string]Kind{
		"takeout-001.ZIP": Zip, "a.tgz": Tar, "a.tar.gz": Tar, "a.tar": Tar, "a.gz": None, "zip": None,
	} {
		require.Equal(t, want, KindOf(name), name)
	}
}

func TestListZipReadsStoredAndDeflated(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.zip")
	f, err := os.Create(p)
	require.NoError(t, err)
	zw := zip.NewWriter(f)
	files := map[string]uint16{"stored.jpg": zip.Store, "deep/deflated.txt": zip.Deflate}
	for name, method := range files {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: method})
		require.NoError(t, err)
		_, err = io.WriteString(w, "content of "+name)
		require.NoError(t, err)
	}
	_, err = zw.CreateHeader(&zip.FileHeader{Name: "folder/"})
	require.NoError(t, err)
	locked, err := zw.CreateRaw(&zip.FileHeader{Name: "locked.txt", Flags: 0x1, UncompressedSize64: 4, CompressedSize64: 4})
	require.NoError(t, err)
	_, err = locked.Write([]byte("abcd"))
	require.NoError(t, err)
	require.NoError(t, zw.Close())
	require.NoError(t, f.Close())

	entries, skipped, err := ListZip(p, func(int64, string) bool { return true })
	require.NoError(t, err)
	require.Equal(t, 1, skipped)
	require.Len(t, entries, 2)
	for _, e := range entries {
		r, err := e.Open()
		require.NoError(t, err)
		body, err := io.ReadAll(r)
		require.NoError(t, err)
		require.NoError(t, r.Close())
		require.Equal(t, "content of "+e.Name, string(body))
		require.EqualValues(t, len(body), e.Size)
	}
}

func TestWalkTarGz(t *testing.T) {
	p := filepath.Join(t.TempDir(), "takeout-1.tgz")
	f, err := os.Create(p)
	require.NoError(t, err)
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	require.NoError(t, tw.WriteHeader(&tar.Header{Name: "dir/", Typeflag: tar.TypeDir}))
	for _, name := range []string{"a.txt", "b.txt"} {
		require.NoError(t, tw.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeReg, Size: 5, Mode: 0o644}))
		_, err := io.WriteString(tw, "hello")
		require.NoError(t, err)
	}
	require.NoError(t, tw.Close())
	require.NoError(t, gz.Close())
	require.NoError(t, f.Close())

	var names []string
	require.NoError(t, WalkTar(context.Background(), p, func(e Entry, r io.Reader) error {
		names = append(names, e.Name)
		return nil
	}))
	require.Equal(t, []string{"a.txt", "b.txt"}, names)
}

func TestBrokenArchivesReturnErrors(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a.zip", "a.tgz"} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("not an archive"), 0o644))
	}
	_, _, err := ListZip(filepath.Join(dir, "a.zip"), func(int64, string) bool { return true })
	require.Error(t, err)
	err = WalkTar(context.Background(), filepath.Join(dir, "a.tgz"), func(Entry, io.Reader) error { return nil })
	require.Error(t, err)
}
