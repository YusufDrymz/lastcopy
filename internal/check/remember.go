package check

import (
	"context"
	"path/filepath"
	"sync"

	"golang.org/x/sync/errgroup"

	"github.com/YusufDrymz/lastcopy/internal/catalog"
	"github.com/YusufDrymz/lastcopy/internal/hash"
	"github.com/YusufDrymz/lastcopy/internal/scan"
)

// Remember reads a drive in full and stores what is on it, so it can vouch for
// files later without being plugged in.
func (e *Engine) Remember(ctx context.Context, path, name string, p *Progress) (catalog.Drive, error) {
	p.start(Listing, 0)
	t, _, err := e.target(path)
	if err != nil {
		return catalog.Drive{}, err
	}
	var bytes int64
	list, err := scan.Walk(ctx, t.Path, scan.Options{Volume: t.Whole, SkipTrash: true, OnFile: func(size int64) {
		p.files.Add(1)
		bytes += size
	}})
	if err != nil {
		return catalog.Drive{}, err
	}

	p.start(Verifying, bytes)
	d := newDisk(t.Volume)
	files := make([]catalog.File, 0, len(list.Files))
	skipped := len(list.Issues)
	var mu sync.Mutex

	eg, reading := errgroup.WithContext(ctx)
	eg.SetLimit(cap(d.slots))
	for _, f := range list.Files {
		if f.Size == 0 {
			continue
		}
		eg.Go(func() error {
			c := &content{disk: d, path: f.Path, size: f.Size, mod: f.ModTime}
			head, sum, err := e.both(reading, c, p)
			if reading.Err() != nil {
				return reading.Err()
			}
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				skipped++
				return nil
			}
			files = append(files, catalog.File{Path: f.Rel, Size: f.Size, ModTime: f.ModTime, Head: head, Sum: sum})
			return nil
		})
	}
	if err := eg.Wait(); err != nil {
		return catalog.Drive{}, err
	}

	if name == "" {
		name = t.Name
	}
	root, err := filepath.Rel(t.Volume.Mount, t.Path)
	if err != nil {
		root = t.Path
	}
	saved, err := e.store.Save(ctx, catalog.Drive{
		Name: name, VolumeID: t.Volume.ID, Root: filepath.ToSlash(root), Whole: t.Whole, Skipped: skipped,
	}, files)
	p.start(Done, 0)
	return saved, err
}

func (e *Engine) both(ctx context.Context, c *content, p *Progress) (head, sum hash.Sum, err error) {
	if head, err = c.head(ctx); err != nil {
		p.done.Add(c.size)
		return head, sum, err
	}
	if c.size <= hash.HeadSize {
		p.done.Add(c.size)
		return head, head, nil
	}
	sum, err = e.full(ctx, c, p)
	return head, sum, err
}
