package check

import (
	"bytes"
	"context"
	"io"
	"runtime"
	"sync"

	"golang.org/x/sync/errgroup"

	"github.com/YusufDrymz/lastcopy/internal/photo"
)

const maxPhoto = 200 << 20

// matchPhotos looks for smaller or recompressed versions of the photos that
// exist only on the source. The result is a hint for the person deciding, the
// photo stays in the missing list.
func (r *run) matchPhotos(ctx context.Context) error {
	var missing []int
	for i := range r.res.Files {
		f := &r.res.Files[i]
		if f.Status == OnlyHere && photo.Supported(f.Rel) {
			missing = append(missing, i)
		}
	}
	if len(missing) == 0 || len(r.images) == 0 {
		return nil
	}
	r.p.start(Photos, int64(len(missing)+len(r.images)))

	var mu sync.Mutex
	var index photo.Index
	prints := make(map[int]photo.Print, len(r.images))
	err := r.eachPrint(ctx, len(r.images), func(n int) *content { return &r.images[n].content }, func(n int, p photo.Print) {
		mu.Lock()
		defer mu.Unlock()
		index.Add(p, n)
		prints[n] = p
	})
	if err != nil {
		return err
	}

	return r.eachPrint(ctx, len(missing), func(n int) *content { return r.contentOf(missing[n]) }, func(n int, p photo.Print) {
		mu.Lock()
		defer mu.Unlock()
		best, ok := index.Find(p)
		if !ok {
			return
		}
		r.res.Files[missing[n]].Similar = &Similar{
			Copy: *r.images[best].copy(), Width: prints[best].Width, Height: prints[best].Height,
			SourceWidth: p.Width, SourceHeight: p.Height,
		}
	})
}

// eachPrint skips pictures that cannot be decoded: no hint is a fine answer.
func (r *run) eachPrint(ctx context.Context, n int, at func(int) *content, use func(int, photo.Print)) error {
	eg, ctx := errgroup.WithContext(ctx)
	eg.SetLimit(runtime.NumCPU())
	for i := range n {
		eg.Go(func() error {
			defer r.p.done.Add(1)
			raw, err := at(i).load(ctx)
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				return nil
			}
			if p, err := photo.Read(bytes.NewReader(raw)); err == nil {
				use(i, p)
			}
			return nil
		})
	}
	return eg.Wait()
}

func (c *content) load(ctx context.Context) ([]byte, error) {
	if c.size > maxPhoto {
		return nil, io.ErrShortBuffer
	}
	if err := c.disk.acquire(ctx); err != nil {
		return nil, err
	}
	defer c.disk.release()
	r, err := c.open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(io.LimitReader(r, c.size))
}
