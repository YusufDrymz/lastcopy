// Package server is the local web interface. It can read any file the user
// can, so every request has to prove it comes from the page we opened.
package server

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/YusufDrymz/lastcopy/internal/catalog"
	"github.com/YusufDrymz/lastcopy/internal/check"
)

const cookie = "lastcopy"

type Server struct {
	store   *catalog.Store
	engine  *check.Engine
	jobs    jobs
	token   string
	version string
	assets  fs.FS
	quit    func()
	thumbs  chan struct{}
}

func New(store *catalog.Store, assets fs.FS, version string, quit func()) *Server {
	return &Server{
		store: store, engine: check.New(store), token: rand.Text(),
		version: version, assets: assets, quit: quit, thumbs: make(chan struct{}, 4),
	}
}

// URL is the address to open once. It trades the token for a cookie.
func (s *Server) URL(addr net.Addr) string {
	return "http://" + addr.String() + "/?key=" + s.token
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/state", s.state)
	mux.HandleFunc("GET /api/volumes", s.volumes)
	mux.HandleFunc("GET /api/browse", s.browse)
	mux.HandleFunc("GET /api/drives", s.drives)
	mux.HandleFunc("POST /api/drives", s.remember)
	mux.HandleFunc("PATCH /api/drives/{id}", s.renameDrive)
	mux.HandleFunc("DELETE /api/drives/{id}", s.forgetDrive)
	mux.HandleFunc("POST /api/preview", s.preview)
	mux.HandleFunc("POST /api/check", s.check)
	mux.HandleFunc("GET /api/job", s.job)
	mux.HandleFunc("POST /api/job/cancel", s.cancel)
	mux.HandleFunc("GET /api/result", s.result)
	mux.HandleFunc("GET /api/result/files", s.files)
	mux.HandleFunc("GET /api/result/folders", s.folders)
	mux.HandleFunc("GET /api/thumb/{i}", s.thumb)
	mux.HandleFunc("POST /api/reveal", s.reveal)
	mux.HandleFunc("POST /api/rescue", s.rescue)
	mux.HandleFunc("GET /api/report.csv", s.reportCSV)
	mux.HandleFunc("GET /api/report.html", s.reportHTML)
	mux.HandleFunc("POST /api/quit", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
		s.quit()
	})
	mux.Handle("GET /", http.FileServerFS(s.assets))
	return s.guard(mux)
}

func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Robots-Tag", "noindex, nofollow")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")

		// A hostile site can point its own domain at 127.0.0.1. The Host header
		// gives it away.
		if !loopback(r.Host) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if key := r.URL.Query().Get("key"); r.URL.Path == "/" && s.valid(key) {
			http.SetCookie(w, &http.Cookie{
				Name: cookie, Value: s.token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode,
			})
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		if c, err := r.Cookie(cookie); err != nil || !s.valid(c.Value) {
			http.Error(w, "Open lastcopy again from the terminal to get a fresh link.", http.StatusUnauthorized)
			return
		}
		if r.Method != http.MethodGet && !sameOrigin(r) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) valid(token string) bool {
	return subtle.ConstantTimeCompare([]byte(token), []byte(s.token)) == 1
}

func loopback(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = hostport
	}
	host = strings.Trim(host, "[]")
	ip := net.ParseIP(host)
	return host == "localhost" || (ip != nil && ip.IsLoopback())
}

func sameOrigin(r *http.Request) bool {
	u, err := url.Parse(r.Header.Get("Origin"))
	return err == nil && u.Host == r.Host
}

type apiError struct {
	Code   string `json:"code"`
	Detail string `json:"detail,omitempty"`
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write response: %v", err)
	}
}

func fail(w http.ResponseWriter, status int, code string, err error) {
	e := apiError{Code: code}
	if err != nil {
		e.Detail = err.Error()
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(e); err != nil {
		log.Printf("write response: %v", err)
	}
}

// failFor maps errors the user can do something about to their own code.
func failFor(w http.ResponseWriter, err error) {
	var dest *check.DestinationError
	switch {
	case errors.As(err, &dest):
		fail(w, http.StatusUnprocessableEntity, "dest_"+string(dest.Rejection.Reason), err)
	case errors.Is(err, errBusy):
		fail(w, http.StatusConflict, "busy", nil)
	case errors.Is(err, catalog.ErrNotFound):
		fail(w, http.StatusNotFound, "not_found", nil)
	default:
		fail(w, http.StatusUnprocessableEntity, errorCode(err), err)
	}
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<20)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		fail(w, http.StatusBadRequest, "bad_request", err)
		return false
	}
	return true
}
