package server

import (
	"bytes"
	"cmp"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/YusufDrymz/lastcopy/internal/check"
	"github.com/YusufDrymz/lastcopy/internal/photo"
	"github.com/YusufDrymz/lastcopy/internal/report"
)

type fileView struct {
	Index int `json:"i"`
	check.File
	Thumb bool `json:"thumb"`
}

// withResult answers with what use returns. The answer is encoded while the
// lock is held, so a rescue cannot change files under it, and sent after, so a
// slow reader cannot hold up a rescue.
func (s *Server) withResult(w http.ResponseWriter, use func(*check.Result) any) {
	s.jobs.mu.RLock()
	res := s.jobs.result
	var body json.RawMessage
	var err error
	if res != nil {
		body, err = json.Marshal(use(res))
	}
	s.jobs.mu.RUnlock()
	switch {
	case res == nil:
		fail(w, http.StatusNotFound, "no_result", nil)
	case err != nil:
		fail(w, http.StatusInternalServerError, "failed", err)
	default:
		reply(w, body)
	}
}

func (s *Server) result(w http.ResponseWriter, _ *http.Request) {
	s.withResult(w, func(res *check.Result) any {
		kinds := map[check.Kind]check.Count{}
		similar := 0
		for i := range res.Files {
			f := &res.Files[i]
			if f.Status != check.OnlyHere {
				continue
			}
			c := kinds[f.Kind]
			kinds[f.Kind] = check.Count{Files: c.Files + 1, Bytes: c.Bytes + f.Size}
			if f.Similar != nil {
				similar++
			}
		}
		return map[string]any{"result": res, "kinds": kinds, "similar": similar, "total": len(res.Files)}
	})
}

type filter struct {
	status check.Status
	kind   check.Kind
	dir    string
	query  string
}

func filterFrom(r *http.Request) filter {
	q := r.URL.Query()
	return filter{
		status: check.Status(q.Get("status")), kind: check.Kind(q.Get("kind")),
		dir: strings.Trim(q.Get("dir"), "/"), query: strings.ToLower(strings.TrimSpace(q.Get("q"))),
	}
}

func (f filter) match(file *check.File) bool {
	return (f.status == "" || file.Status == f.status) &&
		(f.kind == "" || file.Kind == f.kind) &&
		(f.dir == "" || strings.HasPrefix(file.Rel, f.dir+"/")) &&
		(f.query == "" || strings.Contains(strings.ToLower(file.Rel), f.query))
}

func (s *Server) files(w http.ResponseWriter, r *http.Request) {
	f := filterFrom(r)
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	s.withResult(w, func(res *check.Result) any {
		var hits []int
		var size int64
		for i := range res.Files {
			if f.match(&res.Files[i]) {
				hits = append(hits, i)
				size += res.Files[i].Size
			}
		}
		if r.URL.Query().Get("sort") == "size" {
			slices.SortStableFunc(hits, func(a, b int) int { return cmp.Compare(res.Files[b].Size, res.Files[a].Size) })
		}
		page := []fileView{}
		for _, i := range hits[min(max(offset, 0), len(hits)):] {
			if len(page) == limit {
				break
			}
			file := res.Files[i]
			page = append(page, fileView{Index: i, File: file, Thumb: photo.Supported(file.Rel)})
		}
		return map[string]any{"total": len(hits), "bytes": size, "files": page}
	})
}

type folder struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	Files int    `json:"files"`
	Bytes int64  `json:"bytes"`
}

// folders counts matching files per direct subfolder of dir, biggest first.
func (s *Server) folders(w http.ResponseWriter, r *http.Request) {
	f := filterFrom(r)
	s.withResult(w, func(res *check.Result) any {
		byName := map[string]*folder{}
		for i := range res.Files {
			file := &res.Files[i]
			if !f.match(file) {
				continue
			}
			rest := file.Rel
			if f.dir != "" {
				rest = rest[len(f.dir)+1:]
			}
			name, _, deeper := strings.Cut(rest, "/")
			if !deeper {
				continue
			}
			d := byName[name]
			if d == nil {
				d = &folder{Name: name, Path: path.Join(f.dir, name)}
				byName[name] = d
			}
			d.Files++
			d.Bytes += file.Size
		}
		out := make([]*folder, 0, len(byName))
		for _, d := range byName {
			out = append(out, d)
		}
		slices.SortFunc(out, func(a, b *folder) int {
			return cmp.Or(cmp.Compare(b.Bytes, a.Bytes), cmp.Compare(a.Name, b.Name))
		})
		return out
	})
}

// pathOf resolves a file index so that clients never send paths of their own.
func (s *Server) pathOf(i int) (string, bool) {
	s.jobs.mu.RLock()
	defer s.jobs.mu.RUnlock()
	if s.jobs.result == nil || i < 0 || i >= len(s.jobs.result.Files) {
		return "", false
	}
	return s.jobs.result.Files[i].Path(), true
}

func (s *Server) thumb(w http.ResponseWriter, r *http.Request) {
	i, err := strconv.Atoi(r.PathValue("i"))
	p, ok := s.pathOf(i)
	if err != nil || !ok || !photo.Supported(p) {
		http.NotFound(w, r)
		return
	}
	select {
	case s.thumbs <- struct{}{}:
		defer func() { <-s.thumbs }()
	case <-r.Context().Done():
		return
	}
	f, err := os.Open(p)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	img, err := photo.Thumbnail(f, 480)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, max-age=600")
	w.Write(img)
}

func (s *Server) reveal(w http.ResponseWriter, r *http.Request) {
	var req struct {
		File  int    `json:"file"`
		Which string `json:"which"`
	}
	if !decode(w, r, &req) {
		return
	}
	var target string
	s.jobs.mu.RLock()
	if res := s.jobs.result; res != nil && req.File >= 0 && req.File < len(res.Files) {
		f := &res.Files[req.File]
		switch {
		case req.Which == "source":
			target = f.Path()
		case req.Which == "copy" && f.Copy != nil && res.Places[f.Copy.Place].Drive == nil:
			target = f.Copy.Path
		case req.Which == "similar" && f.Similar != nil:
			target = f.Similar.Path
		}
	}
	s.jobs.mu.RUnlock()
	if target == "" {
		fail(w, http.StatusNotFound, "not_found", nil)
		return
	}
	if err := showInFileManager(target); err != nil {
		fail(w, http.StatusUnprocessableEntity, "failed", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) reportCSV(w http.ResponseWriter, _ *http.Request) {
	s.download(w, "text/csv; charset=utf-8", "csv", report.CSV)
}

func (s *Server) reportHTML(w http.ResponseWriter, r *http.Request) {
	s.download(w, "text/html; charset=utf-8", "html", func(out io.Writer, res *check.Result) error {
		return report.HTML(out, res, r.URL.Query().Get("lang"), s.version)
	})
}

func (s *Server) download(w http.ResponseWriter, mime, ext string, write func(io.Writer, *check.Result) error) {
	var buf bytes.Buffer
	var day string
	s.jobs.mu.RLock()
	res := s.jobs.result
	var err error
	if res != nil {
		day = res.FinishedAt.Format("2006-01-02")
		err = write(&buf, res)
	}
	s.jobs.mu.RUnlock()
	switch {
	case res == nil:
		fail(w, http.StatusNotFound, "no_result", nil)
	case err != nil:
		fail(w, http.StatusInternalServerError, "failed", err)
	default:
		w.Header().Set("Content-Type", mime)
		w.Header().Set("Content-Disposition", `attachment; filename="lastcopy-`+day+"."+ext+`"`)
		w.Write(buf.Bytes())
	}
}
