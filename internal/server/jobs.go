package server

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/YusufDrymz/lastcopy/internal/check"
	"github.com/YusufDrymz/lastcopy/internal/rescue"
)

var (
	errBusy  = errors.New("another job is running")
	errStale = errors.New("a newer check has replaced this one")
)

// jobs runs one thing at a time: two scans would only fight over the same
// drives. It also guards the last result.
type jobs struct {
	mu     sync.RWMutex
	cur    *job
	result *check.Result
}

type job struct {
	kind    string // check, remember, rescue
	name    string
	state   string // running, done, failed, cancelled
	code    string
	detail  string
	started time.Time
	ended   time.Time
	cancel  context.CancelFunc
	check   *check.Progress
	rescue  *rescue.Progress
}

type jobView struct {
	Kind    string          `json:"kind"`
	Name    string          `json:"name"`
	State   string          `json:"state"`
	Code    string          `json:"code,omitempty"`
	Detail  string          `json:"detail,omitempty"`
	Seconds float64         `json:"seconds"`
	Check   *check.Snapshot `json:"check,omitempty"`
	Rescue  *rescueView     `json:"rescue,omitempty"`
}

type rescueView struct {
	Files   int64  `json:"files"`
	Failed  int64  `json:"failed"`
	Done    int64  `json:"done"`
	Total   int64  `json:"total"`
	Current string `json:"current"`
}

func (j *jobs) start(jb *job, work func(context.Context) error) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.cur != nil && j.cur.state == "running" {
		return errBusy
	}
	ctx, cancel := context.WithCancel(context.Background())
	jb.state, jb.started, jb.cancel = "running", time.Now(), cancel
	j.cur = jb
	go func() {
		defer cancel()
		err := work(ctx)
		j.mu.Lock()
		defer j.mu.Unlock()
		jb.ended = time.Now()
		switch {
		case errors.Is(err, context.Canceled):
			jb.state = "cancelled"
		case err != nil:
			jb.state, jb.code, jb.detail = "failed", errorCode(err), err.Error()
		default:
			jb.state = "done"
		}
	}()
	return nil
}

func (j *jobs) view() *jobView {
	j.mu.RLock()
	defer j.mu.RUnlock()
	if j.cur == nil {
		return nil
	}
	c := j.cur
	end := c.ended
	if c.state == "running" {
		end = time.Now()
	}
	v := &jobView{
		Kind: c.kind, Name: c.name, State: c.state, Code: c.code, Detail: c.detail,
		Seconds: end.Sub(c.started).Seconds(),
	}
	if c.check != nil {
		s := c.check.Snapshot()
		v.Check = &s
	}
	if c.rescue != nil {
		v.Rescue = &rescueView{
			Files: c.rescue.Files.Load(), Failed: c.rescue.Failed.Load(),
			Done: c.rescue.Done.Load(), Total: c.rescue.Total.Load(), Current: c.rescue.Current(),
		}
	}
	return v
}

func errorCode(err error) string {
	var dest *check.DestinationError
	switch {
	case errors.As(err, &dest):
		return "dest_" + string(dest.Rejection.Reason)
	case errors.Is(err, check.ErrSystemDrive):
		return "system_drive"
	case errors.Is(err, check.ErrNoPlaces):
		return "no_places"
	case errors.Is(err, errStale):
		return "stale"
	case errors.Is(err, rescue.ErrNoSpace):
		return "no_space"
	}
	return "failed"
}

func (s *Server) job(w http.ResponseWriter, _ *http.Request) { reply(w, s.jobs.view()) }

func (s *Server) cancel(w http.ResponseWriter, _ *http.Request) {
	s.jobs.mu.RLock()
	if s.jobs.cur != nil {
		s.jobs.cur.cancel()
	}
	s.jobs.mu.RUnlock()
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) preview(w http.ResponseWriter, r *http.Request) {
	var req check.Request
	if !decode(w, r, &req) {
		return
	}
	target, places, rejected, err := s.engine.Preview(r.Context(), req)
	if err != nil {
		failFor(w, err)
		return
	}
	reply(w, map[string]any{"target": target, "places": orEmpty(places), "rejected": orEmpty(rejected)})
}

func (s *Server) check(w http.ResponseWriter, r *http.Request) {
	var req check.Request
	if !decode(w, r, &req) {
		return
	}
	target, _, _, err := s.engine.Preview(r.Context(), req)
	if err != nil {
		failFor(w, err)
		return
	}
	p := &check.Progress{}
	err = s.jobs.start(&job{kind: "check", name: target.Name, check: p}, func(ctx context.Context) error {
		s.setResult(nil)
		res, err := s.engine.Run(ctx, req, p)
		if err != nil {
			return err
		}
		s.setResult(res)
		return nil
	})
	accepted(w, err)
}

func (s *Server) setResult(res *check.Result) {
	s.jobs.mu.Lock()
	s.jobs.result = res
	s.jobs.mu.Unlock()
}

func (s *Server) remember(w http.ResponseWriter, r *http.Request) {
	var req struct{ Path, Name string }
	if !decode(w, r, &req) {
		return
	}
	p := &check.Progress{}
	name := req.Name
	if name == "" {
		name = req.Path
	}
	accepted(w, s.jobs.start(&job{kind: "remember", name: name, check: p}, func(ctx context.Context) error {
		_, err := s.engine.Remember(ctx, req.Path, req.Name, p)
		return err
	}))
}

func (s *Server) rescue(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Result string `json:"result"`
		Dest   string `json:"dest"`
		Files  []int  `json:"files"` // empty means everything that exists only here
	}
	if !decode(w, r, &req) {
		return
	}
	s.jobs.mu.RLock()
	res := s.jobs.result
	var files []int
	if res != nil {
		files = rescuable(res, req.Files)
	}
	s.jobs.mu.RUnlock()
	// File numbers from an older tab would point at other files here.
	if res == nil || res.ID != req.Result {
		fail(w, http.StatusConflict, "stale", nil)
		return
	}
	if len(files) == 0 {
		fail(w, http.StatusUnprocessableEntity, "nothing_to_rescue", nil)
		return
	}
	if _, err := s.engine.Destination(res, req.Dest); err != nil {
		failFor(w, err)
		return
	}
	p := &rescue.Progress{}
	accepted(w, s.jobs.start(&job{kind: "rescue", name: res.Target.Name, rescue: p}, func(ctx context.Context) error {
		if !s.current(res) {
			return errStale
		}
		out, err := s.engine.Rescue(ctx, res, files, req.Dest, p)
		if out != nil {
			s.jobs.mu.Lock()
			res.ApplyRescue(out)
			s.jobs.mu.Unlock()
		}
		return err
	}))
}

func (s *Server) current(res *check.Result) bool {
	s.jobs.mu.RLock()
	defer s.jobs.mu.RUnlock()
	return s.jobs.result == res
}

func rescuable(res *check.Result, wanted []int) []int {
	open := func(i int) bool {
		return i >= 0 && i < len(res.Files) && res.Files[i].Status == check.OnlyHere
	}
	var files []int
	if len(wanted) == 0 {
		for i := range res.Files {
			if open(i) {
				files = append(files, i)
			}
		}
		return files
	}
	seen := map[int]bool{}
	for _, i := range wanted {
		if open(i) && !seen[i] {
			seen[i] = true
			files = append(files, i)
		}
	}
	return files
}

func accepted(w http.ResponseWriter, err error) {
	if err != nil {
		failFor(w, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func orEmpty[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
