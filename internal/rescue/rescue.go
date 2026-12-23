// Package rescue copies files off a drive and proves that each copy is good.
package rescue

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const partial = ".lastcopy-partial"

var (
	ErrVerify  = errors.New("copy does not match the original")
	ErrChanged = errors.New("file changed while it was being copied")
	ErrNoSpace = errors.New("not enough free space")

	ErrElsewhere = errors.New("the folder leads to another drive")
)

type Item struct {
	Source  string
	Rel     string // slash separated, becomes the path under the destination
	Size    int64
	ModTime time.Time
}

type Outcome struct {
	Item Item
	Path string // where the verified copy is
	Err  error
}

type Progress struct {
	Files, Failed, Done, Total atomic.Int64

	mu      sync.Mutex
	current string
}

func (p *Progress) Current() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.current
}

func (p *Progress) working(on string) {
	p.mu.Lock()
	p.current = on
	p.mu.Unlock()
}

// Run copies items one after another into dest, which has to exist. A failed
// file does not stop the rest; only a cancelled context or a full disk does.
func Run(ctx context.Context, items []Item, dest string, free uint64, p *Progress, done func(int, Outcome)) error {
	var total int64
	for _, it := range items {
		total += it.Size
	}
	p.Total.Store(total)
	// Leave some room: file systems need space for more than file contents.
	if need := uint64(total) + uint64(total)/100 + 64<<20; free < need {
		return fmt.Errorf("%w: need %d bytes, have %d", ErrNoSpace, need, free)
	}
	// A Root cannot be talked out of dest by a symlink that is already there.
	root, err := os.OpenRoot(dest)
	if err != nil {
		return err
	}
	defer root.Close()
	c := &copier{root: root, progress: p, synced: map[string]bool{}}
	if c.device, err = deviceOf(root, "."); err != nil {
		return err
	}

	for i, it := range items {
		before := p.Done.Load()
		p.working(it.Rel)
		name, err := c.copy(ctx, it)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		p.Done.Store(before + it.Size)
		p.Files.Add(1)
		out := Outcome{Item: it, Err: err}
		if err != nil {
			p.Failed.Add(1)
		} else {
			out.Path = filepath.Join(dest, name)
		}
		done(i, out)
	}
	return nil
}

type copier struct {
	root     *os.Root
	device   uint64
	progress *Progress
	synced   map[string]bool
}

func (c *copier) copy(ctx context.Context, it Item) (string, error) {
	name := filepath.FromSlash(path.Clean("/" + it.Rel)[1:])
	if !filepath.IsLocal(name) || name == "." {
		return "", fmt.Errorf("unusable path %q", it.Rel)
	}
	dir := filepath.Dir(name)
	if err := c.root.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if dev, err := deviceOf(c.root, dir); err != nil {
		return "", err
	} else if dev != c.device {
		return "", ErrElsewhere
	}

	src, err := os.Open(it.Source)
	if err != nil {
		return "", err
	}
	defer src.Close()

	tmp := filepath.Join(dir, "."+rand.Text()+partial)
	defer c.root.Remove(tmp)
	want, err := c.write(ctx, tmp, src, it)
	if err != nil {
		return "", err
	}
	// Read back what the disk stored rather than trusting the write.
	got, err := c.reread(ctx, tmp)
	if err != nil {
		return "", err
	}
	if !bytes.Equal(got, want) {
		return "", ErrVerify
	}
	if err := c.root.Chtimes(tmp, time.Time{}, it.ModTime); err != nil {
		return "", err
	}
	final, err := c.place(ctx, tmp, name, it.Size, want)
	if err != nil {
		return "", err
	}
	return final, c.syncUp(dir)
}

func (c *copier) write(ctx context.Context, name string, src *os.File, it Item) ([]byte, error) {
	dst, err := c.root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}
	defer dst.Close()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(dst, h, counter{&c.progress.Done}), &reader{ctx, src})
	if err != nil {
		return nil, err
	}
	info, err := src.Stat()
	if err != nil {
		return nil, err
	}
	if n != it.Size || info.Size() != it.Size || !info.ModTime().Equal(it.ModTime) {
		return nil, ErrChanged
	}
	if err := dst.Sync(); err != nil {
		return nil, err
	}
	return h.Sum(nil), dst.Close()
}

func (c *copier) reread(ctx context.Context, name string) ([]byte, error) {
	f, err := c.root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	bypassCache(f)
	h := sha256.New()
	if _, err := io.Copy(h, &reader{ctx, f}); err != nil {
		return nil, err
	}
	return h.Sum(nil), nil
}

// place moves the verified file to its name without ever replacing another
// file. An identical file already there is good enough, a different one makes
// the new file step aside to "name (2)".
func (c *copier) place(ctx context.Context, tmp, target string, size int64, sum []byte) (string, error) {
	ext := filepath.Ext(target)
	stem := strings.TrimSuffix(target, ext)
	for n := 1; ; n++ {
		name := target
		if n > 1 {
			name = fmt.Sprintf("%s (%d)%s", stem, n, ext)
		}
		// Rename replaces what is in its way. Creating the name first, which
		// only one of us can do, makes sure that is our own empty file.
		hold, err := c.root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if errors.Is(err, fs.ErrExist) {
			if info, err := c.root.Lstat(name); err == nil && info.Mode().IsRegular() && info.Size() == size {
				if existing, err := c.reread(ctx, name); err == nil && bytes.Equal(existing, sum) {
					return name, nil
				}
			}
			continue
		}
		if err != nil {
			return "", err
		}
		if err := hold.Close(); err != nil {
			return "", err
		}
		if err := c.root.Rename(tmp, name); err != nil {
			c.root.Remove(name)
			return "", err
		}
		return name, nil
	}
}

// syncUp makes new names survive a power cut, folder by folder up to the top.
func (c *copier) syncUp(dir string) error {
	for first := true; first || !c.synced[dir]; first = false {
		d, err := c.root.Open(dir)
		if err != nil {
			return err
		}
		err = syncDir(d)
		d.Close()
		if err != nil {
			return err
		}
		c.synced[dir] = true
		if dir == "." {
			return nil
		}
		dir = filepath.Dir(dir)
	}
	return nil
}

type counter struct{ n *atomic.Int64 }

func (c counter) Write(b []byte) (int, error) {
	c.n.Add(int64(len(b)))
	return len(b), nil
}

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
