package check

import (
	"context"
	"fmt"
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

// Rescue copies files, given by index, into a new folder below dest. It leaves
// res alone; the caller applies the outcomes when nobody else is reading it.
func (e *Engine) Rescue(ctx context.Context, res *Result, files []int, dest string, p *rescue.Progress) (Place, map[int]rescue.Outcome, error) {
	place, err := e.Destination(res, dest)
	if err != nil {
		return place, nil, err
	}
	place.Name = folderName(res.Target.Name) + " (rescued)"
	place.Path = filepath.Join(place.Path, place.Name)

	items := make([]rescue.Item, len(files))
	for n, i := range files {
		f := &res.Files[i]
		items[n] = rescue.Item{Source: f.path, Rel: f.Rel, Size: f.Size, ModTime: f.ModTime}
	}
	out := make(map[int]rescue.Outcome, len(files))
	err = rescue.Run(ctx, items, place.Path, free(place.vol), p, func(n int, o rescue.Outcome) { out[files[n]] = o })
	return place, out, err
}

// ApplyRescue marks verified copies and judges again. A failed file keeps its
// status and says why.
func (r *Result) ApplyRescue(place Place, out map[int]rescue.Outcome) {
	n := -1
	for i, p := range r.Places {
		if p.Path == place.Path {
			n = i
		}
	}
	if n < 0 {
		n = len(r.Places)
		r.Places = append(r.Places, place)
	}
	for i, o := range out {
		f := &r.Files[i]
		if o.Err != nil {
			f.Detail = reason(o.Err)
			continue
		}
		f.Status, f.Detail = Copied, ""
		f.Copy = &Copy{Place: n, Path: o.Path}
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
