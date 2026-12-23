// Package archive looks inside zip and tar files, mostly for Google Takeout
// and old backups, without unpacking them to disk.
package archive

import (
	"archive/tar"
	"archive/zip"
	"compress/flate"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

type Kind int

const (
	None Kind = iota
	Zip
	Tar
)

func KindOf(name string) Kind {
	n := strings.ToLower(name)
	switch {
	case strings.HasSuffix(n, ".zip"):
		return Zip
	case strings.HasSuffix(n, ".tar"), strings.HasSuffix(n, ".tar.gz"), strings.HasSuffix(n, ".tgz"):
		return Tar
	}
	return None
}

type Entry struct {
	Name    string
	Size    int64
	ModTime time.Time
	Open    func() (io.ReadCloser, error) // zip only
}

// ListZip returns the entries keep accepts, and how many files it had to pass
// over because they are encrypted or use a compression method we cannot read.
func ListZip(path string, keep func(size int64, name string) bool) (entries []Entry, skipped int, err error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, 0, err
	}
	defer zr.Close()

	for _, f := range zr.File {
		if !f.Mode().IsRegular() {
			continue
		}
		size := int64(f.UncompressedSize64)
		if size < 0 || !keep(size, f.Name) {
			continue
		}
		if f.Flags&0x1 != 0 || (f.Method != zip.Store && f.Method != zip.Deflate) {
			skipped++
			continue
		}
		off, err := f.DataOffset()
		if err != nil {
			skipped++
			continue
		}
		entries = append(entries, Entry{
			Name: f.Name, Size: size, ModTime: f.Modified,
			Open: opener(path, off, int64(f.CompressedSize64), f.Method),
		})
	}
	return entries, skipped, nil
}

// opener reads an entry straight from its offset, so a Takeout with a hundred
// thousand photos does not get its directory parsed again for each one.
func opener(path string, off, n int64, method uint16) func() (io.ReadCloser, error) {
	return func() (io.ReadCloser, error) {
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		raw := io.NewSectionReader(f, off, n)
		if method == zip.Store {
			return entryReader{raw, f}, nil
		}
		return entryReader{flate.NewReader(raw), f}, nil
	}
}

type entryReader struct {
	io.Reader
	file *os.File
}

func (e entryReader) Close() error { return e.file.Close() }

// WalkTar streams a tar file once. visit gets every regular file in order and
// may leave r unread.
func WalkTar(ctx context.Context, path string, visit func(e Entry, r io.Reader) error) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	var r io.Reader = &reader{ctx, f}
	if !strings.HasSuffix(strings.ToLower(path), ".tar") {
		gz, err := gzip.NewReader(r)
		if err != nil {
			return fmt.Errorf("gzip: %w", err)
		}
		defer gz.Close()
		r = gz
	}

	tr := tar.NewReader(r)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		if err := visit(Entry{Name: h.Name, Size: h.Size, ModTime: h.ModTime}, tr); err != nil {
			return err
		}
	}
}

// reader lets a cancel through while a huge entry is being skipped.
type reader struct {
	ctx context.Context
	r   io.Reader
}

func (r *reader) Read(b []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(b)
}
