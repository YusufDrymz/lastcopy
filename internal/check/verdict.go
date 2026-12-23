package check

import "github.com/YusufDrymz/lastcopy/internal/scan"

type Verdict string

const (
	Safe       Verdict = "safe"       // every file was read in full here and somewhere else
	Likely     Verdict = "likely"     // copies are known, but some could not be confirmed today
	NotSafe    Verdict = "not_safe"   // something exists only here
	Incomplete Verdict = "incomplete" // part of the drive could not be checked
	Nothing    Verdict = "nothing"    // no files at all
)

// Reason explains a verdict. Blocking reasons are why it is not Safe, the rest
// is worth knowing before erasing anything.
type Reason struct {
	Code     string   `json:"code"`
	Blocking bool     `json:"blocking"`
	Files    int      `json:"files,omitempty"`
	Bytes    int64    `json:"bytes,omitempty"`
	Names    []string `json:"names,omitempty"`
}

// Judge derives counts, verdict and reasons from the file list. It is called
// again after files have been rescued. Safe is what remains when nothing
// speaks against it, so anything it does not recognise has to speak against it.
func (r *Result) Judge() {
	counts := map[Status]Count{}
	offline, unsure, sameDisk := map[int]Count{}, map[int]Count{}, map[int]Count{}
	undecided := 0
	for i := range r.Files {
		f := &r.Files[i]
		counts[f.Status] = counts[f.Status].add(f.Size)
		switch f.Status {
		case OnlyHere, Unverified:
			continue
		case Empty:
			if f.Size != 0 {
				undecided++
			}
			continue
		case Copied, OfflineCopy, LikelyCopy:
		default:
			undecided++
			continue
		}
		if f.Copy == nil || f.Copy.Place < 0 || f.Copy.Place >= len(r.Places) {
			undecided++
			continue
		}
		n := f.Copy.Place
		switch p := r.Places[n]; {
		case p.Drive != nil:
			offline[n] = offline[n].add(f.Size)
		case p.Unsure:
			unsure[n] = unsure[n].add(f.Size)
		case p.SameDisk:
			sameDisk[n] = sameDisk[n].add(f.Size)
		}
	}
	r.Counts = counts
	r.Reasons = nil

	add := func(code string, blocking bool, c Count, names ...string) {
		if c.Files > 0 {
			r.Reasons = append(r.Reasons, Reason{Code: code, Blocking: blocking, Files: c.Files, Bytes: c.Bytes, Names: names})
		}
	}
	add("only_here", true, counts[OnlyHere])
	add("unverified", true, counts[Unverified])
	add("not_examined", true, Count{Files: len(r.Issues) + undecided})
	add("quick", true, counts[LikelyCopy])
	for n, p := range r.Places {
		add("offline", true, offline[n], p.Name)
		add("unsure_disk", true, unsure[n], p.Name)
		add("same_disk", false, sameDisk[n], p.Name)
	}
	add("trash", false, Count{Files: r.Ignored[scan.Trash] + r.Ignored[scan.RecycleBin]})
	add("empty", false, counts[Empty])
	add("forks", false, Count{Files: r.Forks})
	add("links", false, Count{Files: r.Links})
	add("reused", false, Count{Files: int(r.Reused)})

	switch {
	case counts[OnlyHere].Files > 0:
		r.Verdict = NotSafe
	case counts[Unverified].Files > 0 || len(r.Issues) > 0 || undecided > 0:
		r.Verdict = Incomplete
	case len(r.Files) == 0:
		r.Verdict = Nothing
	case r.blocked():
		r.Verdict = Likely
	default:
		r.Verdict = Safe
	}
}

func (r *Result) blocked() bool {
	for _, reason := range r.Reasons {
		if reason.Blocking {
			return true
		}
	}
	return false
}

func (c Count) add(size int64) Count {
	return Count{Files: c.Files + 1, Bytes: c.Bytes + size}
}
