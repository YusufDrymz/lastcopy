package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/YusufDrymz/lastcopy/internal/catalog"
)

type client struct {
	t    *testing.T
	http *http.Client
	base string // including the secret

	origin string
}

func start(t *testing.T) (*client, *Server) {
	t.Helper()
	store, err := catalog.Open(filepath.Join(t.TempDir(), "catalog.db"))
	require.NoError(t, err)
	t.Cleanup(func() { store.Close() })
	app := New(store, fstest.MapFS{"index.html": {Data: []byte("app")}}, "test", func() {})
	srv := httptest.NewServer(app.Handler())
	t.Cleanup(srv.Close)

	base := strings.TrimSuffix(app.URL(srv.Listener.Addr()), "/")
	return &client{t: t, http: &http.Client{}, base: base, origin: srv.URL}, app
}

func (c *client) do(method, path string, body, into any) int {
	c.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		require.NoError(c.t, json.NewEncoder(&buf).Encode(body))
	}
	req, err := http.NewRequest(method, c.base+path, &buf)
	require.NoError(c.t, err)
	req.Header.Set("Origin", c.origin)
	res, err := c.http.Do(req)
	require.NoError(c.t, err)
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	require.NoError(c.t, err)
	if into != nil {
		require.NoError(c.t, json.Unmarshal(raw, into), string(raw))
	}
	return res.StatusCode
}

func (c *client) wait() jobView {
	c.t.Helper()
	var v jobView
	require.Eventually(c.t, func() bool {
		v = jobView{}
		c.do("GET", "/api/job", nil, &v)
		return v.State != "running"
	}, 10*time.Second, 5*time.Millisecond)
	return v
}

func TestStrangersAreTurnedAway(t *testing.T) {
	c, _ := start(t)
	get := func(url string, change func(*http.Request)) int {
		req, err := http.NewRequest("GET", url, nil)
		require.NoError(t, err)
		if change != nil {
			change(req)
		}
		res, err := c.http.Do(req)
		require.NoError(t, err)
		res.Body.Close()
		return res.StatusCode
	}
	require.Equal(t, http.StatusOK, get(c.base+"/", nil))
	require.Equal(t, http.StatusOK, get(c.base+"/api/state", nil))
	for _, path := range []string{"", "/", "/api/state", "/guess/api/state", "//api/state"} {
		require.Equal(t, http.StatusUnauthorized, get(c.origin+path, nil), path)
	}
	// DNS rebinding: right address, wrong name.
	require.Equal(t, http.StatusForbidden, get(c.base+"/api/state", func(r *http.Request) { r.Host = "evil.example" }))

	for _, origin := range []string{"", "http://evil.example", "http://127.0.0.1:1"} {
		req, err := http.NewRequest("POST", c.base+"/api/job/cancel", nil)
		require.NoError(t, err)
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		res, err := c.http.Do(req)
		require.NoError(t, err)
		res.Body.Close()
		require.Equal(t, http.StatusForbidden, res.StatusCode, origin)
	}
}

func TestPagesAreNotIndexed(t *testing.T) {
	c, _ := start(t)
	res, err := c.http.Get(c.base + "/")
	require.NoError(t, err)
	res.Body.Close()
	require.Equal(t, "noindex, nofollow", res.Header.Get("X-Robots-Tag"))
	require.Contains(t, res.Header.Get("Content-Security-Policy"), "default-src 'self'")
}

func write(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
	require.NoError(t, os.WriteFile(p, []byte(body), 0o644))
}

func TestCheckBrowseAndRescue(t *testing.T) {
	c, _ := start(t)
	old, home := t.TempDir(), t.TempDir()
	write(t, old, "photos/2009/a.jpg", "only here, not really a picture")
	write(t, old, "photos/b.jpg", "both")
	write(t, old, "docs/=1+1.txt", "only here too")
	write(t, home, "b.jpg", "both")

	require.Equal(t, http.StatusNotFound, c.do("GET", "/api/result", nil, nil))
	require.Equal(t, http.StatusAccepted, c.do("POST", "/api/check", map[string]any{"source": old, "places": []string{home}}, nil))
	require.Equal(t, "done", c.wait().State)

	var sum struct {
		Total  int
		Kinds  map[string]struct{ Files int }
		Result struct{ ID, Verdict string }
	}
	c.do("GET", "/api/result", nil, &sum)
	require.Equal(t, 3, sum.Total)
	require.Equal(t, "not_safe", sum.Result.Verdict)
	require.Equal(t, 1, sum.Kinds["photo"].Files)

	var page struct {
		Total int
		Files []struct {
			I   int
			Rel string
		}
	}
	c.do("GET", "/api/result/files?status=only_here&dir=photos", nil, &page)
	require.Equal(t, 1, page.Total)
	require.Equal(t, "photos/2009/a.jpg", page.Files[0].Rel)
	c.do("GET", "/api/result/files?q=B.JPG&offset=-5", nil, &page)
	require.Equal(t, 1, page.Total)
	c.do("GET", "/api/result/files?offset=99", nil, &page)
	require.Empty(t, page.Files)

	var folders []folder
	c.do("GET", "/api/result/folders?status=only_here", nil, &folders)
	require.Len(t, folders, 2)
	c.do("GET", "/api/result/folders?status=only_here&dir=photos", nil, &folders)
	require.Equal(t, "photos/2009", folders[0].Path)

	var e apiError
	require.Equal(t, http.StatusUnprocessableEntity, c.do("POST", "/api/rescue", map[string]any{"result": sum.Result.ID, "dest": filepath.Join(old, "docs")}, &e))
	require.Equal(t, "dest_inside_source", e.Code)
	require.Equal(t, http.StatusConflict, c.do("POST", "/api/rescue", map[string]any{"result": "older", "dest": home}, &e))
	require.Equal(t, "stale", e.Code)
	require.Equal(t, http.StatusAccepted, c.do("POST", "/api/rescue", map[string]any{"result": sum.Result.ID, "dest": home, "files": []int{0, 1, 2, 2, 77, -1}}, nil))
	done := c.wait()
	require.Equal(t, "done", done.State)
	require.EqualValues(t, 2, done.Rescue.Files)

	c.do("GET", "/api/result", nil, &sum)
	require.NotEqual(t, "not_safe", sum.Result.Verdict)
	require.Equal(t, http.StatusUnprocessableEntity, c.do("POST", "/api/rescue", map[string]any{"result": sum.Result.ID, "dest": home}, &e))
	require.Equal(t, "nothing_to_rescue", e.Code)

	res, err := c.http.Get(c.base + "/api/report.csv")
	require.NoError(t, err)
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	require.Contains(t, res.Header.Get("Content-Disposition"), ".csv")
	require.Equal(t, 4, strings.Count(string(body), "\n"))
}

func TestRememberAndForget(t *testing.T) {
	c, _ := start(t)
	drive := t.TempDir()
	write(t, drive, "a.txt", "a")
	require.Equal(t, http.StatusAccepted, c.do("POST", "/api/drives", map[string]string{"path": drive, "name": "Blue"}, nil))
	require.Equal(t, "done", c.wait().State)

	var drives []catalog.Drive
	c.do("GET", "/api/drives", nil, &drives)
	require.Len(t, drives, 1)
	require.Equal(t, "Blue", drives[0].Name)
	path := "/api/drives/" + "1"
	require.Equal(t, http.StatusBadRequest, c.do("PATCH", path, map[string]string{"name": "  "}, nil))
	require.Equal(t, http.StatusNoContent, c.do("PATCH", path, map[string]string{"name": "Red"}, nil))
	require.Equal(t, http.StatusNoContent, c.do("DELETE", path, nil, nil))
	require.Equal(t, http.StatusNotFound, c.do("DELETE", path, nil, nil))
}

func TestOnlyListedFilesAreServed(t *testing.T) {
	c, _ := start(t)
	for _, path := range []string{"/api/thumb/0", "/api/thumb/-1", "/api/thumb/x", "/api/thumb/..%2f..%2fetc%2fpasswd"} {
		require.Equal(t, http.StatusNotFound, c.do("GET", path, nil, nil), path)
	}
	require.Equal(t, http.StatusNotFound, c.do("POST", "/api/reveal", map[string]any{"file": 0, "which": "source"}, nil))
}

func TestBrowseShowsFoldersAndArchives(t *testing.T) {
	c, _ := start(t)
	dir := t.TempDir()
	write(t, dir, "sub/a.txt", "a")
	write(t, dir, "takeout-1.zip", "z")
	write(t, dir, "note.txt", "n")
	write(t, dir, ".hidden/a", "h")
	var out struct{ Entries []dirEntry }
	require.Equal(t, http.StatusOK, c.do("GET", "/api/browse?path="+dir, nil, &out))
	require.Len(t, out.Entries, 2)
	require.Equal(t, "sub", out.Entries[0].Name)
	require.True(t, out.Entries[1].Archive)
	require.Equal(t, http.StatusUnprocessableEntity, c.do("GET", "/api/browse?path="+filepath.Join(dir, "nope"), nil, nil))
}
