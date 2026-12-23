package check

import (
	"context"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/YusufDrymz/lastcopy/internal/archive"
	"github.com/YusufDrymz/lastcopy/internal/catalog"
	"github.com/YusufDrymz/lastcopy/internal/hash"
	"github.com/YusufDrymz/lastcopy/internal/photo"
	"github.com/YusufDrymz/lastcopy/internal/scan"
)

// listing collects what one place has to offer. Each place fills its own, so
// they can run in parallel and still be merged in a stable order.
type listing struct {
	run    *run
	n      int
	place  *Place
	found  []*found
	images []*found
	drop   bool
}

func (r *run) listPlaces(ctx context.Context) error {
	lists := make([]*listing, len(r.res.Places))
	eg, ctx := errgroup.WithContext(ctx)
	for n := range r.res.Places {
		l := &listing{run: r, n: n, place: &r.res.Places[n]}
		lists[n] = l
		eg.Go(func() error {
			if l.place.Drive != nil {
				return l.remembered(ctx)
			}
			return l.live(ctx)
		})
	}
	if err := eg.Wait(); err != nil {
		return err
	}

	usable := 0
	for _, l := range lists {
		if l.drop {
			r.res.Rejected = append(r.res.Rejected, Rejection{
				Name: l.place.Name, Drive: l.place.Drive.ID, Reason: SameDrive,
			})
			continue
		}
		usable++
		for _, f := range l.found {
			r.found[f.size] = append(r.found[f.size], f)
		}
		r.images = append(r.images, l.images...)
	}
	if usable == 0 {
		return &NoPlacesError{r.res.Rejected}
	}
	return nil
}

func (l *listing) wants(size int64) bool { return len(l.run.wanted[size]) > 0 }

func (l *listing) live(ctx context.Context) error {
	if archive.KindOf(l.place.Path) != archive.None {
		if info, err := os.Stat(l.place.Path); err == nil && !info.IsDir() {
			return l.archive(ctx, l.place.Path)
		}
	}
	list, err := scan.Walk(ctx, l.place.Path, scan.Options{
		Volume:    l.place.Path == l.place.vol.Mount,
		SkipTrash: true,
		Exclude:   l.run.plan.info,
		OnFile:    l.count,
		Keep: func(size int64, name string) bool {
			return l.wants(size) || l.opens(name) || l.isImage(size, name)
		},
	})
	if err != nil {
		return err
	}
	l.place.Issues = list.Issues
	for _, f := range list.Files {
		l.add(&found{content: content{
			disk: l.run.disks[l.n], path: f.Path, size: f.Size, mod: f.ModTime,
		}, place: l.n})
		if l.opens(f.Path) {
			if err := l.archive(ctx, f.Path); err != nil {
				return err
			}
		}
	}
	return nil
}

func (l *listing) count(size int64) {
	l.place.Files++
	l.place.Bytes += size
	l.run.p.seen.Add(1)
}

// minPhoto keeps icons and web assets out. A project folder has tens of
// thousands of them and none is a shrunken holiday picture.
const minPhoto = 10 << 10

func (l *listing) isImage(size int64, name string) bool {
	return l.run.req.Photos && size >= minPhoto && photo.Supported(name)
}

// opens says which archives met along the way are worth looking into. Zip has
// a directory; a tar must be read end to end, so only Takeout ones qualify.
func (l *listing) opens(p string) bool {
	switch archive.KindOf(p) {
	case archive.Zip:
		return true
	case archive.Tar:
		return strings.HasPrefix(strings.ToLower(filepath.Base(p)), "takeout-")
	}
	return false
}

func (l *listing) add(f *found) {
	if l.wants(f.size) {
		l.found = append(l.found, f)
	}
	name := f.path
	if f.inner != "" {
		name = f.inner
	}
	if l.isImage(f.size, name) && !f.offline {
		l.images = append(l.images, f)
	}
}

func (l *listing) archive(ctx context.Context, p string) error {
	l.run.p.working(p)
	var err error
	if archive.KindOf(p) == archive.Zip {
		err = l.zip(p)
	} else {
		err = l.tar(ctx, p)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		l.place.Issues = append(l.place.Issues, scan.Issue{Path: p, Reason: scan.Unreadable, Detail: reason(err)})
	}
	return nil
}

func (l *listing) zip(p string) error {
	holder, err := stampOf(p)
	if err != nil {
		return err
	}
	entries, skipped, err := archive.ListZip(p, func(size int64, name string) bool {
		return l.wants(size) || l.isImage(size, name)
	})
	if err != nil {
		return err
	}
	for _, e := range entries {
		l.run.p.seen.Add(1)
		l.add(&found{content: content{
			disk: l.run.disks[l.n], path: p, size: e.Size, mod: e.ModTime, entry: e.Open,
		}, place: l.n, inner: e.Name, holder: holder})
	}
	if skipped > 0 {
		l.place.Issues = append(l.place.Issues, scan.Issue{Path: p, Reason: scan.Unsupported, Detail: "encrypted or unusual entries"})
	}
	return nil
}

func (l *listing) tar(ctx context.Context, p string) error {
	d := l.run.disks[l.n]
	if err := d.acquire(ctx); err != nil {
		return err
	}
	defer d.release()
	holder, err := stampOf(p)
	if err != nil {
		return err
	}
	return archive.WalkTar(ctx, p, func(e archive.Entry, r io.Reader) error {
		l.run.p.seen.Add(1)
		if !l.wants(e.Size) {
			return nil
		}
		head, sum, err := hash.Both(ctx, r, e.Size, nil)
		if err != nil {
			return err
		}
		l.found = append(l.found, &found{
			content: content{disk: d, path: p, size: e.Size, mod: e.ModTime},
			place:   l.n, inner: e.Name, holder: holder, head: &head, sum: &sum,
		})
		return nil
	})
}

func (l *listing) remembered(ctx context.Context) error {
	var own map[identity]bool
	if l.place.Unsure {
		own = map[identity]bool{}
		for i := range l.run.res.Files {
			f := &l.run.res.Files[i]
			own[identify(f.Rel, f.Size, f.ModTime)] = true
		}
	}
	all, same := 0, 0
	err := l.run.store.Files(ctx, l.place.Drive.ID,
		func(size int64) bool { return own != nil || l.wants(size) },
		func(f catalog.File) {
			if own != nil {
				all++
				if own[identify(f.Path, f.Size, f.ModTime)] {
					same++
				}
			}
			l.run.p.seen.Add(1)
			l.add(&found{
				content: content{path: f.Path, size: f.Size, mod: f.ModTime},
				place:   l.n, head: &f.Head, sum: &f.Sum, offline: true,
			})
		})
	l.drop = own != nil && same*2 >= all
	return err
}

// identity is how a file looks from the outside. When most of a remembered
// drive looks like the drive being checked, assume it is that drive.
type identity struct {
	name string
	size int64
	mod  int64
}

func identify(p string, size int64, mod time.Time) identity {
	return identity{path.Base(p), size, mod.Unix()}
}
