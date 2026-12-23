package check

import (
	"sync"
	"sync/atomic"
)

type Phase string

const (
	Listing   Phase = "listing"
	Comparing Phase = "comparing" // first bytes only
	Verifying Phase = "verifying" // whole files
	Photos    Phase = "photos"
	Done      Phase = "done"
)

type Snapshot struct {
	Phase         Phase  `json:"phase"`
	Files         int64  `json:"files"` // on the drive being checked
	Seen          int64  `json:"seen"`  // in the places
	Done          int64  `json:"done"`
	Total         int64  `json:"total"` // bytes while verifying, files otherwise
	OnlyHere      int64  `json:"onlyHere"`
	OnlyHereBytes int64  `json:"onlyHereBytes"`
	Current       string `json:"current"`
}

// Progress is written by the engine and polled by whoever is showing it.
type Progress struct {
	files, seen, done, total atomic.Int64
	onlyHere, onlyHereBytes  atomic.Int64
	reused                   atomic.Int64 // hashes taken from an earlier run

	mu      sync.Mutex
	phase   Phase
	current string
}

func (p *Progress) Snapshot() Snapshot {
	p.mu.Lock()
	phase, current := p.phase, p.current
	p.mu.Unlock()
	return Snapshot{
		Phase: phase, Current: current,
		Files: p.files.Load(), Seen: p.seen.Load(),
		Done: p.done.Load(), Total: p.total.Load(),
		OnlyHere: p.onlyHere.Load(), OnlyHereBytes: p.onlyHereBytes.Load(),
	}
}

func (p *Progress) start(phase Phase, total int64) {
	p.done.Store(0)
	p.total.Store(total)
	p.mu.Lock()
	p.phase, p.current = phase, ""
	p.mu.Unlock()
}

func (p *Progress) working(on string) {
	p.mu.Lock()
	p.current = on
	p.mu.Unlock()
}

func (p *Progress) missing(size int64) {
	p.onlyHere.Add(1)
	p.onlyHereBytes.Add(size)
}
