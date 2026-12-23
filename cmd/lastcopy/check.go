package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/YusufDrymz/lastcopy/internal/catalog"
	"github.com/YusufDrymz/lastcopy/internal/check"
	"github.com/YusufDrymz/lastcopy/internal/report"
	"github.com/YusufDrymz/lastcopy/internal/rescue"
)

func checkCmd(ctx context.Context, store *catalog.Store, args []string) (int, error) {
	fs := flag.NewFlagSet("lastcopy check", flag.ContinueOnError)
	remembered := fs.String("remembered", "", `also trust remembered drives: "all" or comma separated IDs`)
	quick := fs.Bool("quick", false, "compare size and first bytes only; never answers \"safe\"")
	photos := fs.Bool("photos", false, "look for smaller versions of missing photos")
	rescueTo := fs.String("rescue-to", "", "copy the missing files into a new folder here")
	csvPath := fs.String("csv", "", "write every file with its status to this CSV file")
	htmlPath := fs.String("html", "", "write a printable report to this file")
	asJSON := fs.Bool("json", false, "print the summary as JSON")
	limit := fs.Int("n", 20, "how many missing files to print")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: lastcopy check [options] DRIVE PLACE...")
		fs.PrintDefaults()
	}
	paths, err := parseMixed(fs, args)
	if err != nil {
		return exitError, err
	}
	if len(paths) == 0 || (len(paths) == 1 && *remembered == "") {
		fs.Usage()
		return exitError, errors.New("name a drive to check and at least one place to compare it with")
	}
	ids, err := driveIDs(ctx, store, *remembered)
	if err != nil {
		return exitError, err
	}

	for _, path := range []string{*csvPath, *htmlPath} {
		if path == "" {
			continue
		}
		if _, err := os.Lstat(path); err == nil {
			return exitError, fmt.Errorf("%s already exists", path)
		}
	}

	engine := check.New(store)
	p := &check.Progress{}
	stop := showProgress(func() string { return checkLine(p.Snapshot()) })
	res, err := engine.Run(ctx, check.Request{
		Source: paths[0], Places: paths[1:], Drives: ids, Quick: *quick, Photos: *photos,
	}, p)
	stop()
	var none *check.NoPlacesError
	if errors.As(err, &none) {
		for _, r := range none.Rejected {
			fmt.Fprintf(os.Stderr, "Cannot use %s: %s\n", r.Name, rejections[r.Reason])
		}
	}
	if err != nil {
		return exitError, err
	}

	if *rescueTo != "" {
		if err := rescueMissing(ctx, engine, res, *rescueTo); err != nil {
			return exitError, err
		}
	}
	if err := writeFile(*csvPath, func(w io.Writer) error { return report.CSV(w, res) }); err != nil {
		return exitError, err
	}
	if err := writeFile(*htmlPath, func(w io.Writer) error { return report.HTML(w, res, "en", buildVersion()) }); err != nil {
		return exitError, err
	}

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(res); err != nil {
			return exitError, err
		}
	} else {
		printResult(os.Stdout, res, *limit)
	}
	return exitCode(res.Verdict), nil
}

func exitCode(v check.Verdict) int {
	switch v {
	case check.Safe, check.Nothing:
		return exitSafe
	case check.NotSafe:
		return exitNotSafe
	}
	return exitUncertain
}

// parseMixed lets options appear before, between and after the paths.
func parseMixed(fs *flag.FlagSet, args []string) ([]string, error) {
	var paths []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		if fs.NArg() == 0 {
			return paths, nil
		}
		// Everything after "--" is a path, even if it starts with a dash.
		if n := len(args) - fs.NArg(); n > 0 && args[n-1] == "--" {
			return append(paths, fs.Args()...), nil
		}
		paths = append(paths, fs.Arg(0))
		args = fs.Args()[1:]
	}
}

func driveIDs(ctx context.Context, store *catalog.Store, list string) ([]int64, error) {
	if list == "" {
		return nil, nil
	}
	var ids []int64
	if list == "all" {
		drives, err := store.Drives(ctx)
		for _, d := range drives {
			ids = append(ids, d.ID)
		}
		return ids, err
	}
	for s := range strings.SplitSeq(list, ",") {
		id, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("-remembered: %q is not a drive ID", s)
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func rescueMissing(ctx context.Context, engine *check.Engine, res *check.Result, dest string) error {
	var files []int
	for i := range res.Files {
		if res.Files[i].Status == check.OnlyHere {
			files = append(files, i)
		}
	}
	if len(files) == 0 {
		return nil
	}
	p := &rescue.Progress{}
	stop := showProgress(func() string {
		return fmt.Sprintf("copying %s of %s  %s", report.Bytes(p.Done.Load()), report.Bytes(p.Total.Load()), p.Current())
	})
	out, err := engine.Rescue(ctx, res, files, dest, p)
	stop()
	if err != nil {
		return err
	}
	res.ApplyRescue(out)
	fmt.Fprintf(os.Stderr, "Copied %d files to %s, %d failed.\n", out.Files()-int(p.Failed.Load()), out.Place.Path, p.Failed.Load())
	return nil
}

func writeFile(path string, write func(io.Writer) error) error {
	if path == "" {
		return nil
	}
	// The path could be one of the copies that were just confirmed.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if err := write(f); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
