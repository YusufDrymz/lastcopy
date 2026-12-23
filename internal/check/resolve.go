package check

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/YusufDrymz/lastcopy/internal/archive"
	"github.com/YusufDrymz/lastcopy/internal/catalog"
	"github.com/YusufDrymz/lastcopy/internal/scan"
	"github.com/YusufDrymz/lastcopy/internal/volume"
)

var (
	ErrSystemDrive = errors.New("this drive holds the running system")
	ErrNoPlaces    = errors.New("no usable place to look for copies")
)

// NoPlacesError carries the reason every single place was turned down.
type NoPlacesError struct{ Rejected []Rejection }

func (e *NoPlacesError) Error() string { return ErrNoPlaces.Error() }

func (e *NoPlacesError) Is(target error) bool { return target == ErrNoPlaces }

type Engine struct {
	store    *catalog.Store
	volumeOf func(string) (volume.Volume, error)
	mounted  func() ([]volume.Volume, error)
}

func New(store *catalog.Store) *Engine {
	return &Engine{store: store, volumeOf: volume.Of, mounted: volume.List}
}

type plan struct {
	target   Target
	info     fs.FileInfo
	places   []Place
	rejected []Rejection
}

// Preview resolves a request without reading any file contents, so the UI can
// explain a bad choice before a long run starts.
func (e *Engine) Preview(ctx context.Context, req Request) (Target, []Place, []Rejection, error) {
	p, err := e.resolve(ctx, req)
	if err != nil {
		return Target{}, nil, nil, err
	}
	return p.target, p.places, p.rejected, nil
}

func (e *Engine) resolve(ctx context.Context, req Request) (*plan, error) {
	p := &plan{}
	var err error
	if p.target, p.info, err = e.target(req.Source); err != nil {
		return nil, err
	}
	for _, path := range req.Places {
		if err := e.addLive(p, path); err != nil {
			return nil, err
		}
	}
	if len(req.Drives) == 0 {
		return p, nil
	}
	// A remembered drive may be plugged in right now, as another partition of
	// the disk being checked for instance.
	attached, err := e.mounted()
	if err != nil {
		return nil, err
	}
	for _, id := range req.Drives {
		d, err := e.store.Drive(ctx, id)
		if err != nil {
			return nil, err
		}
		p.addRemembered(d, attached)
	}
	return p, nil
}

func (e *Engine) target(source string) (Target, fs.FileInfo, error) {
	path, err := canonical(source)
	if err != nil {
		return Target{}, nil, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return Target{}, nil, err
	}
	if !info.IsDir() {
		return Target{}, nil, fmt.Errorf("%s: not a folder", path)
	}
	vol, err := e.volumeOf(path)
	if err != nil {
		return Target{}, nil, err
	}
	t := Target{Path: path, Name: filepath.Base(path), Volume: vol}
	if mount, err := os.Stat(vol.Mount); err == nil && os.SameFile(info, mount) && !vol.Partial {
		t.Whole = true
		t.Name = vol.Name
	}
	if t.Whole && vol.System {
		return Target{}, nil, ErrSystemDrive
	}
	return t, info, nil
}

func (e *Engine) addLive(p *plan, place string) error {
	reject := func(reason RejectReason, detail string) {
		p.rejected = append(p.rejected, Rejection{Name: filepath.Base(place), Path: place, Reason: reason, Detail: detail})
	}
	path, err := canonical(place)
	if err != nil {
		reject(NoAccess, err.Error())
		return nil
	}
	info, err := os.Stat(path)
	if err != nil {
		reject(NoAccess, err.Error())
		return nil
	}
	if !info.IsDir() && archive.KindOf(path) == archive.None {
		reject(NoAccess, "not a folder, zip or tar file")
		return nil
	}
	if scan.Within(path, p.info) {
		reject(InsideSource, "")
		return nil
	}
	for _, other := range p.places {
		if other.Path == path {
			return nil
		}
	}
	vol, err := e.volumeOf(path)
	if err != nil {
		reject(NoAccess, err.Error())
		return nil
	}

	pl := Place{Name: filepath.Base(path), Path: path, vol: vol}
	if path == vol.Mount {
		pl.Name = vol.Name
	}
	rel := volume.Relate(p.target.Volume, vol)
	switch {
	case rel == volume.SameDisk && p.target.Whole:
		reject(OnSameDisk, vol.Name)
		return nil
	case rel == volume.SameDisk:
		pl.SameDisk = true
	case rel == volume.Unknown:
		// For a folder on a local disk, file identity already rules out
		// counting it twice. The same share mounted twice can not be ruled out.
		pl.Unsure = p.target.Whole || vol.Network
	}
	p.places = append(p.places, pl)
	return nil
}

// addRemembered refuses the old catalog of the very drive being checked, which
// would otherwise vouch for every single file on it.
func (p *plan) addRemembered(d catalog.Drive, attached []volume.Volume) {
	if d.VolumeID != "" && d.VolumeID == p.target.Volume.ID {
		p.rejected = append(p.rejected, Rejection{Name: d.Name, Drive: d.ID, Reason: SameDrive})
		return
	}
	for _, v := range attached {
		if d.VolumeID != "" && v.ID == d.VolumeID && p.target.Whole && volume.Relate(p.target.Volume, v) == volume.SameDisk {
			p.rejected = append(p.rejected, Rejection{Name: d.Name, Drive: d.ID, Reason: OnSameDisk, Detail: v.Name})
			return
		}
	}
	p.places = append(p.places, Place{
		Name: d.Name, Drive: &d, Files: d.Files, Bytes: d.Bytes,
		// With no ID on either side it might be this same drive. The engine
		// compares the file lists before trusting it.
		Unsure: d.VolumeID == "" && p.target.Volume.ID == "",
	})
}

func canonical(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(abs)
}
