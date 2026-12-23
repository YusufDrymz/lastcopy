// Package rescue copies files off a drive and proves that each copy is good.
package rescue

import (
	"bytes"
	"context"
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

// Run copies items one after another. A failed file does not stop the rest;
// only a cancelled context or a full disk does.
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
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	for i, it := range items {
		before := p.Done.Load()
		p.working(it.Rel)
		target, err := one(ctx, it, dest, p)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		p.Done.Store(before + it.Size)
		p.Files.Add(1)
		if err != nil {
			p.Failed.Add(1)
		}
		done(i, Outcome{Item: it, Path: target, Err: err})
	}
	return nil
}

func one(ctx context.Context, it Item, dest string, p *Progress) (string, error) {
	rel := path.Clean("/" + it.Rel)[1:]
	if rel == "" || !filepath.IsLocal(filepath.FromSlash(rel)) {
		return "", fmt.Errorf("unusable path %q", it.Rel)
	}
	target := filepath.Join(dest, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return "", err
	}

	src, err := os.Open(it.Source)
	if err != nil {
		return "", err
	}
	defer src.Close()

	tmp, err := os.CreateTemp(filepath.Dir(target), ".*"+partial)
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	want, err := copyInto(ctx, tmp, src, it, p)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", err
	}

	// Read back what the disk stored rather than trusting the write.
	got, err := reread(ctx, tmp.Name())
	if err != nil {
		return "", err
	}
	if !bytes.Equal(got, want) {
		return "", ErrVerify
	}
	if err := os.Chtimes(tmp.Name(), time.Time{}, it.ModTime); err != nil {
		return "", err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return "", err
	}
	return place(ctx, tmp.Name(), target, it.Size, want)
}

func copyInto(ctx context.Context, dst, src *os.File, it Item, p *Progress) ([]byte, error) {
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(dst, h, counter{&p.Done}), &reader{ctx, src})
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
	return h.Sum(nil), dst.Sync()
}

func reread(ctx context.Context, name string) ([]byte, error) {
	f, err := openUncached(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, &reader{ctx, f}); err != nil {
		return nil, err
	}
	return h.Sum(nil), nil
}

// place moves the verified file to its name without ever replacing another
// file. An identical file already there is good enough, a different one makes
// the new file step aside to "name (2)".
func place(ctx context.Context, tmp, target string, size int64, sum []byte) (string, error) {
	ext := filepath.Ext(target)
	stem := strings.TrimSuffix(target, ext)
	for n := 1; ; n++ {
		name := target
		if n > 1 {
			name = fmt.Sprintf("%s (%d)%s", stem, n, ext)
		}
		if info, err := os.Lstat(name); err == nil {
			if info.Mode().IsRegular() && info.Size() == size {
				if existing, err := reread(ctx, name); err == nil && bytes.Equal(existing, sum) {
					return name, nil
				}
			}
			continue
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		// Rename replaces silently on Unix, Link refuses. FAT and exFAT have
		// no hard links, there the Lstat above has to do.
		if err := os.Link(tmp, name); err == nil {
			return name, syncDir(filepath.Dir(name))
		} else if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err := os.Rename(tmp, name); err != nil {
			return "", err
		}
		return name, syncDir(filepath.Dir(name))
	}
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
