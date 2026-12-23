package check

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/YusufDrymz/lastcopy/internal/rescue"
	"github.com/YusufDrymz/lastcopy/internal/volume"
)

// DestinationError says why files must not be rescued to a place.
type DestinationError struct{ Rejection Rejection }

func (e *DestinationError) Error() string {
	return fmt.Sprintf("cannot rescue to %s: %s", e.Rejection.Path, e.Rejection.Reason)
}

// Destination applies the same rules as for places: a copy on the disk that is
// about to be erased would be no rescue at all.
func (e *Engine) Destination(res *Result, dest string) (Place, error) {
	info, err := os.Stat(res.Target.Path)
	if err != nil {
		return Place{}, err
	}
	p := &plan{target: res.Target, info: info}
	if err := e.addLive(p, dest); err != nil {
		return Place{}, err
	}
	if len(p.rejected) > 0 {
		return Place{}, &DestinationError{p.rejected[0]}
	}
	if at, err := os.Stat(p.places[0].Path); err != nil {
		return Place{}, err
	} else if !at.IsDir() {
		return Place{}, &DestinationError{Rejection{Path: dest, Reason: NoAccess, Detail: "not a folder"}}
	}
	return p.places[0], nil
}

// Rescued is what a rescue achieved, including a new look at everything else:
// the check it builds on may be hours old.
type Rescued struct {
	Place Place
	files map[int]rescue.Outcome
	after after
}

// Files is how many files were tried, failures included.
func (r *Rescued) Files() int { return len(r.files) }

// Rescue copies files, given by index, into a new folder below dest. It leaves
// res alone; the caller applies the outcome when nobody else is reading res.
// Files copied before an error are returned along with it.
func (e *Engine) Rescue(ctx context.Context, res *Result, files []int, dest string, p *rescue.Progress) (*Rescued, error) {
	place, err := e.Destination(res, dest)
	if err != nil {
		return nil, err
	}
	name := folderName(res.Target.Name) + " (rescued)"
	folder := filepath.Join(place.Path, name)
	if err := os.Mkdir(folder, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, err
	}
	// Judge the folder itself as well. If it was there before, it could be a
	// link to anywhere, including the drive that is about to be erased.
	if place, err = e.Destination(res, folder); err != nil {
		return nil, err
	}
	place.Name = name

	items := make([]rescue.Item, len(files))
	for n, i := range files {
		f := &res.Files[i]
		items[n] = rescue.Item{Source: f.path, Rel: f.Rel, Size: f.Size, ModTime: f.ModTime}
	}
	out := &Rescued{Place: place, files: make(map[int]rescue.Outcome, len(files))}
	err = rescue.Run(ctx, items, place.Path, free(place.vol), p, func(n int, o rescue.Outcome) { out.files[files[n]] = o })
	// Also after a cancel, so what was copied counts for something.
	var lookErr error
	if out.after, lookErr = e.look(context.WithoutCancel(ctx), res); lookErr != nil {
		return nil, lookErr
	}
	return out, err
}

// ApplyRescue marks verified copies and judges again. A failed file keeps its
// status and says why.
func (r *Result) ApplyRescue(out *Rescued) {
	r.apply(out.after)
	n := -1
	for i, p := range r.Places {
		if p.Drive == nil && p.Path == out.Place.Path {
			n = i
		}
	}
	if n < 0 {
		n = len(r.Places)
		r.Places = append(r.Places, out.Place)
	}
	for i, o := range out.files {
		f := &r.Files[i]
		if o.Err != nil {
			f.Detail = reason(o.Err)
			continue
		}
		f.Status, f.Detail = Copied, ""
		f.Copy = &Copy{Place: n, Path: o.Path}
		f.Copy.touch()
	}
	r.Judge()
}

func free(v volume.Volume) uint64 {
	if now, err := volume.Of(v.Mount); err == nil && now.Free > 0 {
		return now.Free
	}
	return v.Free
}

func folderName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '-'
		}
		return r
	}, name)
	if name = strings.Trim(name, " ."); name == "" {
		return "drive"
	}
	return name
}
