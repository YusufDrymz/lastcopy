package main

import (
	"fmt"
	"io"
	"os"
	"slices"
	"time"

	"github.com/YusufDrymz/lastcopy/internal/check"
	"github.com/YusufDrymz/lastcopy/internal/report"
)

// showProgress redraws one status line on a terminal and stays silent in pipes.
func showProgress(line func() string) (stop func()) {
	info, err := os.Stderr.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return func() {}
	}
	quit, finished := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(finished)
		tick := time.NewTicker(200 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-quit:
				fmt.Fprint(os.Stderr, "\r\x1b[K")
				return
			case <-tick.C:
				s := []rune(line())
				if len(s) > 78 {
					s = append(s[:77], '…')
				}
				fmt.Fprintf(os.Stderr, "\r\x1b[K%s", string(s))
			}
		}
	}()
	return func() { close(quit); <-finished }
}

func checkLine(s check.Snapshot) string {
	switch s.Phase {
	case check.Listing:
		return fmt.Sprintf("listing files  %d on the drive, %d elsewhere", s.Files, s.Seen)
	case check.Comparing:
		return fmt.Sprintf("comparing  %d of %d sizes", s.Done, s.Total)
	case check.Verifying:
		return fmt.Sprintf("reading  %s of %s  only here so far: %d", report.Bytes(s.Done), report.Bytes(s.Total), s.OnlyHere)
	case check.Photos:
		return fmt.Sprintf("comparing photos  %d of %d", s.Done, s.Total)
	}
	return ""
}

var headlines = map[check.Verdict]string{
	check.Safe:       "SAFE TO ERASE",
	check.Likely:     "PROBABLY SAFE, NOT CONFIRMED",
	check.NotSafe:    "DO NOT ERASE YET",
	check.Incomplete: "COULD NOT CHECK EVERYTHING",
	check.Nothing:    "NO FILES FOUND",
}

func printResult(w io.Writer, res *check.Result, limit int) {
	headline := headlines[res.Verdict]
	if res.Verdict == check.Safe && !res.Target.Whole {
		headline = "SAFE TO DELETE THIS FOLDER"
	}
	fmt.Fprintf(w, "%s: %s\n\n", headline, res.Target.Path)
	safe := res.Counts[check.Copied]
	fmt.Fprintf(w, "  %d files checked, %d (%s) confirmed elsewhere\n", len(res.Files), safe.Files, report.Bytes(safe.Bytes))
	for _, line := range report.Reasons(res, "en") {
		fmt.Fprintf(w, "  %s\n", line)
	}
	for _, r := range res.Rejected {
		fmt.Fprintf(w, "  Ignored %s: %s\n", r.Name, rejections[r.Reason])
	}

	missing := slices.Collect(func(yield func(*check.File) bool) {
		for i := range res.Files {
			if f := &res.Files[i]; f.Status == check.OnlyHere && !yield(f) {
				return
			}
		}
	})
	if len(missing) == 0 || limit <= 0 {
		return
	}
	slices.SortStableFunc(missing, func(a, b *check.File) int { return int(min(1, max(-1, b.Size-a.Size))) })
	fmt.Fprintln(w, "\nOnly here, biggest first:")
	for i, f := range missing {
		if i == limit {
			fmt.Fprintf(w, "  ... and %d more, use -csv for the full list\n", len(missing)-limit)
			break
		}
		fmt.Fprintf(w, "  %8s  %s", report.Bytes(f.Size), f.Rel)
		if s := f.Similar; s != nil {
			fmt.Fprintf(w, "  (smaller version: %s, %dx%d)", s.Path, s.Width, s.Height)
		}
		fmt.Fprintln(w)
	}
}

var rejections = map[check.RejectReason]string{
	check.InsideSource: "it is on the drive being checked",
	check.OnSameDisk:   "it is on the same physical disk",
	check.SameDrive:    "it is an earlier catalog of this same drive",
	check.NoAccess:     "it could not be opened",
}
