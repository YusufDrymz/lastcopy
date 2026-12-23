package server

import (
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/YusufDrymz/lastcopy/internal/archive"
	"github.com/YusufDrymz/lastcopy/internal/volume"
)

func (s *Server) state(w http.ResponseWriter, _ *http.Request) {
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	s.jobs.mu.RLock()
	has := s.jobs.result != nil
	s.jobs.mu.RUnlock()
	reply(w, map[string]any{
		"version": s.version, "os": runtime.GOOS, "home": home, "job": s.jobs.view(), "hasResult": has,
	})
}

func (s *Server) volumes(w http.ResponseWriter, _ *http.Request) {
	vols, err := volume.List()
	if err != nil {
		fail(w, http.StatusInternalServerError, "failed", err)
		return
	}
	reply(w, orEmpty(vols))
}

type dirEntry struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Archive bool   `json:"archive,omitempty"`
}

// browse lists folders and archives for the picker. Nothing else is shown,
// since nothing else can be picked.
func (s *Server) browse(w http.ResponseWriter, r *http.Request) {
	dir := r.URL.Query().Get("path")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			fail(w, http.StatusInternalServerError, "failed", err)
			return
		}
		dir = home
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		fail(w, http.StatusBadRequest, "bad_request", err)
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		fail(w, http.StatusUnprocessableEntity, "no_access", err)
		return
	}
	out := []dirEntry{}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		p := filepath.Join(dir, e.Name())
		isDir := e.IsDir()
		if e.Type()&os.ModeSymlink != 0 {
			info, err := os.Stat(p)
			isDir = err == nil && info.IsDir()
		}
		switch {
		case isDir:
			out = append(out, dirEntry{Name: e.Name(), Path: p})
		case archive.KindOf(e.Name()) != archive.None:
			out = append(out, dirEntry{Name: e.Name(), Path: p, Archive: true})
		}
	}
	parent := filepath.Dir(dir)
	if parent == dir {
		parent = ""
	}
	reply(w, map[string]any{"path": dir, "parent": parent, "entries": out})
}

func (s *Server) drives(w http.ResponseWriter, r *http.Request) {
	drives, err := s.store.Drives(r.Context())
	if err != nil {
		fail(w, http.StatusInternalServerError, "failed", err)
		return
	}
	reply(w, drives)
}

func (s *Server) renameDrive(w http.ResponseWriter, r *http.Request) {
	var req struct{ Name string }
	id, ok := driveID(w, r)
	if !ok || !decode(w, r, &req) {
		return
	}
	if req.Name = strings.TrimSpace(req.Name); req.Name == "" {
		fail(w, http.StatusBadRequest, "bad_request", nil)
		return
	}
	if err := s.store.Rename(r.Context(), id, req.Name); err != nil {
		failFor(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) forgetDrive(w http.ResponseWriter, r *http.Request) {
	id, ok := driveID(w, r)
	if !ok {
		return
	}
	if err := s.store.Forget(r.Context(), id); err != nil {
		failFor(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func driveID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		fail(w, http.StatusBadRequest, "bad_request", err)
		return 0, false
	}
	return id, true
}
