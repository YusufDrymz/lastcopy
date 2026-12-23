package check

import (
	"context"
	"crypto/rand"
	"runtime"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/YusufDrymz/lastcopy/internal/hash"
	"github.com/YusufDrymz/lastcopy/internal/scan"
)

// workers bounds the number of size groups in flight. How hard each drive is
// hit is decided by its own slots.
var workers = max(8, runtime.NumCPU())

type run struct {
	*Engine
	req  Request
	plan *plan
	res  *Result
	p    *Progress

	source *disk
	disks  []*disk            // parallel to res.Places
	wanted map[int64][]int    // size -> indexes into res.Files
	found  map[int64][]*found // size -> possible copies
	images []*found           // photos in the places, whatever their size
	mu     sync.Mutex
}

// found is a file in one of the places that could turn out to be a copy.
type found struct {
	content
	place   int
	inner   string
	holder  fileStamp // the archive, for entries inside one
	head    *hash.Sum
	sum     *hash.Sum // known up front for remembered drives and tar entries
	offline bool
}

// fileStamp is how a file looks from the outside.
type fileStamp struct {
	size int64
	mod  time.Time
}

func (f *found) copy() *Copy {
	at := fileStamp{f.size, f.mod}
	if f.inner != "" {
		at = f.holder
	}
	return &Copy{Place: f.place, Path: f.path, Inner: f.inner, size: at.size, mod: at.mod}
}

func (e *Engine) Run(ctx context.Context, req Request, p *Progress) (*Result, error) {
	started := time.Now()
	p.start(Listing, 0)
	pl, err := e.resolve(ctx, req)
	if err != nil {
		return nil, err
	}
	if len(pl.places) == 0 {
		return nil, &NoPlacesError{pl.rejected}
	}
	if err := e.store.Prune(ctx); err != nil {
		return nil, err
	}
	r := &run{
		Engine: e, req: req, plan: pl, p: p,
		res: &Result{
			Target: pl.target, Places: pl.places, Rejected: pl.rejected,
			ID: rand.Text(), Quick: req.Quick, StartedAt: started,
		},
		source: newDisk(pl.target.Volume),
		wanted: map[int64][]int{}, found: map[int64][]*found{},
	}
	for _, place := range pl.places {
		r.disks = append(r.disks, newDisk(place.vol))
	}

	for _, step := range []func(context.Context) error{r.listSource, r.listPlaces, r.compare} {
		if err := step(ctx); err != nil {
			return nil, err
		}
	}
	if req.Photos {
		if err := r.matchPhotos(ctx); err != nil {
			return nil, err
		}
	}
	r.res.Reused = p.reused.Load()
	if err := r.lastLook(ctx); err != nil {
		return nil, err
	}
	r.res.FinishedAt = time.Now()
	r.res.Judge()
	p.start(Done, 0)
	return r.res, nil
}

func (r *run) listSource(ctx context.Context) error {
	list, err := scan.Walk(ctx, r.plan.target.Path, scan.Options{
		Volume: r.plan.target.Whole,
		OnFile: func(int64) { r.p.files.Add(1) },
	})
	if err != nil {
		return err
	}
	r.res.Issues, r.res.Links, r.res.Forks, r.res.Ignored = list.Issues, list.Links, list.Forks, list.Ignored
	r.res.Files = make([]File, len(list.Files))
	for i, f := range list.Files {
		r.res.Files[i] = File{
			Rel: f.Rel, Size: f.Size, ModTime: f.ModTime, Kind: KindOf(f.Rel),
			path: f.Path,
		}
		if f.Size == 0 {
			r.res.Files[i].Status = Empty
			continue
		}
		r.wanted[f.Size] = append(r.wanted[f.Size], i)
	}
	return nil
}

func (r *run) contentOf(i int) *content {
	f := &r.res.Files[i]
	return &content{disk: r.source, path: f.path, size: f.Size, mod: f.ModTime}
}

func (r *run) compare(ctx context.Context) error {
	r.p.start(Comparing, int64(len(r.wanted)))
	groups, err := r.groupByHead(ctx)
	if err != nil {
		return err
	}
	var total int64
	for _, g := range groups {
		total += g.cost()
	}
	r.p.start(Verifying, total)

	eg, ctx := errgroup.WithContext(ctx)
	eg.SetLimit(workers)
	for _, g := range groups {
		eg.Go(func() error { return r.settle(ctx, g) })
	}
	return eg.Wait()
}

// group holds files that share size and first bytes, on both sides.
type group struct {
	size  int64
	files []int
	found []*found
}

// cost is the expected number of bytes to read: every source file, plus one
// copy. Further copies are only read when the first one disagrees.
func (g *group) cost() int64 {
	if g.size <= hash.HeadSize {
		return 0
	}
	n := int64(len(g.files))
	if !g.found[0].offline {
		n++
	}
	return n * g.size
}

// groupByHead pairs up files by size and first bytes. A file without a partner
// here is known to exist only on the source, long before the slow part starts.
func (r *run) groupByHead(ctx context.Context) ([]*group, error) {
	var groups []*group
	eg, ctx := errgroup.WithContext(ctx)
	eg.SetLimit(workers)
	for size, files := range r.wanted {
		eg.Go(func() error {
			defer r.p.done.Add(1)
			gs, err := r.headsOf(ctx, size, files)
			if err != nil {
				return err
			}
			r.mu.Lock()
			groups = append(groups, gs...)
			r.mu.Unlock()
			return nil
		})
	}
	return groups, eg.Wait()
}

func (r *run) headsOf(ctx context.Context, size int64, files []int) ([]*group, error) {
	partners := r.found[size]
	if len(partners) == 0 {
		r.onlyHere(files...)
		return nil, nil
	}
	byHead := map[hash.Sum]*group{}
	for _, i := range files {
		head, err := r.contentOf(i).head(ctx)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			r.unverified(i, err)
			continue
		}
		g := byHead[head]
		if g == nil {
			g = &group{size: size}
			byHead[head] = g
		}
		g.files = append(g.files, i)
	}
	if len(byHead) == 0 {
		return nil, nil
	}
	for _, f := range partners {
		if f.head == nil {
			head, err := f.content.head(ctx)
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if err != nil {
				r.placeIssue(f, err)
				continue
			}
			f.head = &head
		}
		if g := byHead[*f.head]; g != nil {
			g.found = append(g.found, f)
		}
	}
	var out []*group
	for _, g := range byHead {
		if len(g.found) == 0 {
			r.onlyHere(g.files...)
			continue
		}
		out = append(out, g)
	}
	return out, nil
}

// settle decides the fate of one group by reading whole files.
func (r *run) settle(ctx context.Context, g *group) error {
	if r.req.Quick && g.size > hash.HeadSize {
		for _, i := range g.files {
			r.matched(i, LikelyCopy, g.found[0])
		}
		r.p.done.Add(g.cost())
		return nil
	}

	pending := map[hash.Sum][]int{}
	for _, i := range g.files {
		sum, err := r.sourceSum(ctx, i, g)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			r.unverified(i, err)
			continue
		}
		pending[sum] = append(pending[sum], i)
	}

	budget := 1
	for _, f := range g.found {
		if len(pending) == 0 {
			break
		}
		if f.sum == nil {
			if g.size <= hash.HeadSize {
				f.sum = f.head
			} else {
				if budget--; budget < 0 {
					r.p.total.Add(g.size)
				}
				sum, err := r.full(ctx, &f.content, r.p)
				if ctx.Err() != nil {
					return ctx.Err()
				}
				if err != nil {
					r.placeIssue(f, err)
					continue
				}
				f.sum = &sum
			}
		}
		r.assign(pending, f)
	}
	for _, files := range pending {
		r.onlyHere(files...)
	}
	return nil
}

func (r *run) sourceSum(ctx context.Context, i int, g *group) (hash.Sum, error) {
	if g.size <= hash.HeadSize {
		// The head covered the whole file, so every member has this content.
		return *g.found[0].head, nil
	}
	return r.full(ctx, r.contentOf(i), r.p)
}

// assign marks the files f is a copy of and removes them from pending.
func (r *run) assign(pending map[hash.Sum][]int, f *found) {
	files := pending[*f.sum]
	if len(files) == 0 {
		return
	}
	status := Copied
	if f.offline {
		status = OfflineCopy
	}
	var left []int
	for _, i := range files {
		if !f.offline && f.inner == "" && sameFile(r.res.Files[i].path, f.path) {
			left = append(left, i)
			continue
		}
		r.matched(i, status, f)
	}
	if len(left) == 0 {
		delete(pending, *f.sum)
		return
	}
	pending[*f.sum] = left
}

// The three methods below each touch one file that no other goroutine owns.

func (r *run) matched(i int, status Status, f *found) {
	r.res.Files[i].Status = status
	r.res.Files[i].Copy = f.copy()
}

func (r *run) unverified(i int, err error) {
	r.res.Files[i].Status = Unverified
	r.res.Files[i].Detail = reason(err)
}

func (r *run) onlyHere(files ...int) {
	for _, i := range files {
		r.res.Files[i].Status = OnlyHere
		r.p.missing(r.res.Files[i].Size)
	}
}

func (r *run) placeIssue(f *found, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	pl := &r.res.Places[f.place]
	pl.Issues = append(pl.Issues, scan.Issue{Path: f.path, Reason: scan.Unreadable, Detail: reason(err)})
}
