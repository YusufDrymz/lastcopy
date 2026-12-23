// Package scan lists the files under a folder and keeps track of everything it
// could not look at. What was skipped matters as much as what was found.
package scan

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"time"
)

type Reason string

const (
	Unreadable  Reason = "unreadable"
	OnlineOnly  Reason = "online_only"
	OtherVolume Reason = "other_volume"
	Unsupported Reason = "unsupported"
	Changed     Reason = "changed"
	OldMacFile  Reason = "resource_fork"
)

type File struct {
	Path    string // absolute
	Rel     string // relative to the root, slash separated
	Size    int64
	ModTime time.Time
}

// Issue is something inside the root that may hold data but was not examined.
type Issue struct {
	Path   string `json:"path"`
	Reason Reason `json:"reason"`
	Detail string `json:"detail,omitempty"`
}

type Result struct {
	Files   []File
	Issues  []Issue
	Links   int            // symlinks, never followed
	Forks   int            // files with a resource fork next to their contents
	Ignored map[string]int // OS bookkeeping such as .DS_Store, by rule
}

type Options struct {
	// Volume says that root is the top of a volume, where the OS keeps folders
	// of its own.
	Volume bool
	// SkipTrash leaves out trash folders at any depth. A file in the trash is
	// about to go away, so it cannot be somebody's backup.
	SkipTrash bool
	// Exclude is a directory to stay out of, compared by identity rather than
	// by name so that bind mounts and firmlinks cannot sneak past it.
	Exclude fs.FileInfo
	// Keep drops files early. Nil keeps everything.
	Keep func(size int64, name string) bool
	// OnFile is called for every regular file, kept or not.
	OnFile func(size int64)
}

type walker struct {
	ctx  context.Context
	opts Options
	dev  uint64
	res  *Result
}

// Walk lists root without following symlinks and without leaving its volume.
func Walk(ctx context.Context, root string, opts Options) (*Result, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s: not a folder", root)
	}
	w := &walker{ctx: ctx, opts: opts, dev: device(info), res: &Result{Ignored: map[string]int{}}}
	if err := w.dir(root, ""); err != nil {
		return nil, err
	}
	return w.res, nil
}

func (w *walker) dir(abs, rel string) error {
	if err := w.ctx.Err(); err != nil {
		return err
	}
	entries, err := os.ReadDir(abs)
	if err != nil {
		// ReadDir hands back what it got before failing; keep that part.
		w.issue(abs, Unreadable, err)
	}
	for _, e := range entries {
		name := e.Name()
		p, r := filepath.Join(abs, name), path.Join(rel, name)
		if rule := w.ignored(e, r); rule != "" {
			w.ignore(rule, p)
			continue
		}
		switch typ := e.Type(); {
		case typ&fs.ModeSymlink != 0:
			w.res.Links++
		case typ.IsDir():
			if err := w.enter(e, p, r); err != nil {
				return err
			}
		case typ.IsRegular():
			w.file(e, p, r)
		case typ&(fs.ModeNamedPipe|fs.ModeSocket|fs.ModeDevice|fs.ModeCharDevice) != 0:
			// Holds no data of its own.
		default:
			w.issue(p, Unsupported, nil)
		}
	}
	return nil
}

func (w *walker) enter(e fs.DirEntry, p, r string) error {
	info, err := e.Info()
	if err != nil {
		w.issue(p, Unreadable, err)
		return nil
	}
	if w.opts.Exclude != nil && os.SameFile(info, w.opts.Exclude) {
		return nil
	}
	if device(info) != w.dev {
		w.issue(p, OtherVolume, nil)
		return nil
	}
	return w.dir(p, r)
}

func (w *walker) file(e fs.DirEntry, p, r string) {
	info, err := e.Info()
	if err != nil {
		w.issue(p, Unreadable, err)
		return
	}
	if skip, fork := companion(p, e.Name(), info.Size()); skip {
		w.res.Ignored["._*"]++
		if fork {
			w.res.Forks++
		}
		return
	}
	if w.opts.OnFile != nil {
		w.opts.OnFile(info.Size())
	}
	if w.opts.Keep != nil && !w.opts.Keep(info.Size(), e.Name()) {
		return
	}
	// Bind mounts and firmlinks can put a file from elsewhere in this folder.
	if device(info) != w.dev {
		w.issue(p, OtherVolume, nil)
		return
	}
	if onlineOnly(info) {
		w.issue(p, OnlineOnly, nil)
		return
	}
	if fork := resourceFork(p); fork > 0 {
		if info.Size() == 0 {
			w.issue(p, OldMacFile, nil)
			return
		}
		w.res.Forks++
	}
	w.res.Files = append(w.res.Files, File{
		Path: p, Rel: r, Size: info.Size(), ModTime: info.ModTime(),
	})
}

func (w *walker) issue(p string, reason Reason, err error) {
	is := Issue{Path: p, Reason: reason}
	if err != nil {
		is.Detail = cause(err)
	}
	w.res.Issues = append(w.res.Issues, is)
}

// cause drops the operation and path that os errors repeat.
func cause(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return err.Error()
}

// Within reports whether p is dir or lies inside it, comparing directories by
// identity. String prefixes miss case differences, bind mounts and firmlinks.
func Within(p string, dir fs.FileInfo) bool {
	for {
		if info, err := os.Stat(p); err == nil && os.SameFile(info, dir) {
			return true
		}
		parent := filepath.Dir(p)
		if parent == p {
			return false
		}
		p = parent
	}
}
