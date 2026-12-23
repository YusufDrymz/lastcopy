package check

import (
	"context"
	"os"
	"time"

	"github.com/YusufDrymz/lastcopy/internal/scan"
	"github.com/YusufDrymz/lastcopy/internal/volume"
)

func stampOf(path string) (fileStamp, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return fileStamp{}, err
	}
	return fileStamp{info.Size(), info.ModTime()}, nil
}

// after is what changed between reading the files and giving the answer. On a
// big drive hours lie in between.
type after struct {
	issues []scan.Issue // everything on the source that was not examined
	lost   []int        // files whose copy is not there any more
}

func (r *run) lastLook(ctx context.Context) error {
	a, err := r.look(ctx, r.res)
	if err != nil {
		return err
	}
	r.res.apply(a)
	return nil
}

// look lists the source again and checks that every copy still sits where it
// was found. It reads no contents and does not touch res.
func (e *Engine) look(ctx context.Context, res *Result) (after, error) {
	var a after
	list, err := scan.Walk(ctx, res.Target.Path, scan.Options{Volume: res.Target.Whole})
	if err != nil {
		return a, err
	}
	a.issues = list.Issues
	changed := func(path string) {
		a.issues = append(a.issues, scan.Issue{Path: path, Reason: scan.Changed})
	}
	if !e.sameVolume(res.Target.Path, res.Target.Volume) {
		changed(res.Target.Path)
	}

	known := make(map[string]int, len(res.Files))
	for i := range res.Files {
		known[res.Files[i].Rel] = i
	}
	for _, f := range list.Files {
		i, ok := known[f.Rel]
		if !ok || res.Files[i].Size != f.Size || !res.Files[i].ModTime.Equal(f.ModTime) {
			changed(f.Path)
		}
	}

	gone := make([]bool, len(res.Places))
	for n, p := range res.Places {
		gone[n] = p.Drive == nil && !e.sameVolume(p.Path, p.vol)
	}
	seen := map[string]bool{} // archives hold many copies, one look is enough
	for i := range res.Files {
		if ctx.Err() != nil {
			return a, ctx.Err()
		}
		f := &res.Files[i]
		if (f.Status != Copied && f.Status != LikelyCopy) || f.Copy == nil || res.Places[f.Copy.Place].Drive != nil {
			continue
		}
		there := !gone[f.Copy.Place]
		if there {
			var ok bool
			if there, ok = seen[f.Copy.Path]; !ok {
				there = f.Copy.unchanged()
				seen[f.Copy.Path] = there
			}
		}
		if !there {
			a.lost = append(a.lost, i)
		}
	}
	return a, nil
}

func (c *Copy) unchanged() bool {
	now, err := stampOf(c.Path)
	return err == nil && now.size == c.size && now.mod.Equal(c.mod)
}

func (e *Engine) sameVolume(path string, was volume.Volume) bool {
	now, err := e.volumeOf(path)
	return err == nil && now.Mount == was.Mount && now.ID == was.ID && now.Device == was.Device
}

func (r *Result) apply(a after) {
	r.Issues = a.issues
	for _, i := range a.lost {
		r.Files[i].Status, r.Files[i].Copy = Unverified, nil
		r.Files[i].Detail = "the copy moved or changed during the check"
	}
}

// touch gives a rescued copy its stamp. FAT rounds times, so what was asked
// for is not always what was stored.
func (c *Copy) touch() {
	if at, err := stampOf(c.Path); err == nil {
		c.size, c.mod = at.size, at.mod
	} else {
		c.mod = time.Time{}
	}
}
