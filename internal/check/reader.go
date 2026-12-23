package check

import (
	"context"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/YusufDrymz/lastcopy/internal/catalog"
	"github.com/YusufDrymz/lastcopy/internal/hash"
	"github.com/YusufDrymz/lastcopy/internal/volume"
)

// disk limits how many files are read from one place at a time. Parallel
// reads make a spinning drive seek itself to a crawl.
type disk struct {
	vol   volume.Volume
	slots chan struct{}
}

func newDisk(v volume.Volume) *disk {
	n := 1
	switch {
	case v.SolidState:
		n = 4
	case v.Network:
		n = 2
	}
	return &disk{vol: v, slots: make(chan struct{}, n)}
}

func (d *disk) acquire(ctx context.Context) error {
	select {
	case d.slots <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (d *disk) release() { <-d.slots }

// content is a file as it was listed. Reads fail if it no longer looks like that.
type content struct {
	disk  *disk
	path  string
	size  int64
	mod   time.Time
	entry func() (io.ReadCloser, error) // set for archive entries
}

func (c *content) open() (io.ReadCloser, error) {
	if c.entry != nil {
		return c.entry()
	}
	f, err := os.Open(c.path)
	if err != nil {
		return nil, err
	}
	if err := c.unchanged(f); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func (c *content) unchanged(f *os.File) error {
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if info.Size() != c.size || !info.ModTime().Equal(c.mod) {
		return hash.ErrChanged
	}
	return nil
}

func (c *content) head(ctx context.Context) (hash.Sum, error) {
	if err := c.disk.acquire(ctx); err != nil {
		return hash.Sum{}, err
	}
	defer c.disk.release()
	r, err := c.open()
	if err != nil {
		return hash.Sum{}, err
	}
	defer r.Close()
	if c.size <= hash.HeadSize {
		// Same bytes, but Full also insists that nothing follows them.
		return hash.Full(ctx, r, c.size, nil)
	}
	return hash.Head(r, c.size)
}

// full hashes the whole file, or reuses a recent hash of the same file state.
// Progress always moves by exactly the file size.
func (e *Engine) full(ctx context.Context, c *content, p *Progress) (hash.Sum, error) {
	if err := c.disk.acquire(ctx); err != nil {
		return hash.Sum{}, err
	}
	defer c.disk.release()

	var read int64
	defer func() { p.done.Add(c.size - read) }()

	r, err := c.open()
	if err != nil {
		return hash.Sum{}, err
	}
	defer r.Close()
	f, _ := r.(*os.File)
	key := c.key(f)
	if sum, ok, err := e.store.CachedHash(ctx, key); err != nil {
		return sum, err
	} else if ok {
		p.reused.Add(1)
		return sum, nil
	}

	p.working(c.path)
	sum, err := hash.Full(ctx, r, c.size, func(n int) {
		read += int64(n)
		p.done.Add(int64(n))
	})
	if err != nil || f == nil {
		return sum, err
	}
	if err := c.unchanged(f); err != nil {
		return sum, err
	}
	return sum, e.store.CacheHash(ctx, key, sum)
}

// key is empty, and so never cached, for archive entries.
func (c *content) key(f *os.File) catalog.Key {
	if f == nil {
		return catalog.Key{}
	}
	return catalog.Key{
		VolumeID: c.disk.vol.ID, Path: volumePath(c.disk.vol, c.path),
		Size: c.size, ModTime: c.mod, Changed: changeTime(f),
	}
}

// volumePath makes a path independent of where the volume is mounted today.
func volumePath(v volume.Volume, path string) string {
	rel, err := filepath.Rel(v.Mount, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return path
	}
	return filepath.ToSlash(rel)
}

// sameFile catches hard links and the same share reached by two routes. That
// is one file with two names, not a copy.
func sameFile(a, b string) bool {
	ia, err := os.Stat(a)
	if err != nil {
		return false
	}
	ib, err := os.Stat(b)
	return err == nil && os.SameFile(ia, ib)
}

func reason(err error) string {
	if pe, ok := err.(*fs.PathError); ok {
		return pe.Err.Error()
	}
	return err.Error()
}
