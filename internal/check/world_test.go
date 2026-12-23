package check

import (
	"context"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/YusufDrymz/lastcopy/internal/catalog"
	"github.com/YusufDrymz/lastcopy/internal/hash"
	"github.com/YusufDrymz/lastcopy/internal/scan"
	"github.com/YusufDrymz/lastcopy/internal/volume"
)

// world is a set of temp folders that the engine believes are drives.
type world struct {
	t      *testing.T
	engine *Engine
	store  *catalog.Store
	vols   []volume.Volume
}

func newWorld(t *testing.T) *world {
	t.Helper()
	store, err := catalog.Open(filepath.Join(t.TempDir(), "catalog.db"))
	require.NoError(t, err)
	t.Cleanup(func() { store.Close() })
	w := &world{t: t, store: store, engine: New(store)}
	w.engine.mounted = func() ([]volume.Volume, error) { return w.vols, nil }
	w.engine.volumeOf = func(p string) (volume.Volume, error) {
		for _, v := range w.vols {
			info, err := os.Stat(v.Mount)
			if err == nil && scan.Within(p, info) {
				return v, nil
			}
		}
		return volume.Volume{}, volume.ErrNotFound
	}
	return w
}

// drive mounts a new volume. An empty disk name means unknown hardware.
func (w *world) drive(name, disk string) string {
	w.t.Helper()
	mount, err := filepath.EvalSymlinks(w.t.TempDir())
	require.NoError(w.t, err)
	v := volume.Volume{ID: "id-" + name, Name: name, Mount: mount}
	if disk != "" {
		v.Disks = []string{disk}
	}
	w.vols = append(w.vols, v)
	return mount
}

func (w *world) volume(name string) *volume.Volume {
	for i := range w.vols {
		if w.vols[i].Name == name {
			return &w.vols[i]
		}
	}
	w.t.Fatalf("no volume %s", name)
	return nil
}

func (w *world) write(root, rel string, body []byte) string {
	w.t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	require.NoError(w.t, os.MkdirAll(filepath.Dir(p), 0o755))
	require.NoError(w.t, os.WriteFile(p, body, 0o644))
	return p
}

func (w *world) run(req Request) *Result {
	w.t.Helper()
	res, err := w.engine.Run(context.Background(), req, &Progress{})
	require.NoError(w.t, err)
	for _, f := range res.Files {
		require.NotEmpty(w.t, f.Status, "%s was left undecided", f.Rel)
	}
	return res
}

func (w *world) remember(path string) int64 {
	w.t.Helper()
	d, err := w.engine.Remember(context.Background(), path, "", &Progress{})
	require.NoError(w.t, err)
	return d.ID
}

func statusOf(t *testing.T, res *Result, rel string) Status {
	t.Helper()
	return fileOf(t, res, rel).Status
}

func fileOf(t *testing.T, res *Result, rel string) *File {
	t.Helper()
	for i := range res.Files {
		if res.Files[i].Rel == rel {
			return &res.Files[i]
		}
	}
	t.Fatalf("%s is not in the result", rel)
	return nil
}

func codes(res *Result) []string {
	out := []string{}
	for _, r := range res.Reasons {
		out = append(out, r.Code)
	}
	return out
}

func random(seed uint64, n int) []byte {
	r := rand.New(rand.NewPCG(seed, 1))
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(r.Uint32())
	}
	return b
}

const big = 3*hash.HeadSize + 11
