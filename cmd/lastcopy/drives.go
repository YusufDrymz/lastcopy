package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"text/tabwriter"

	"github.com/YusufDrymz/lastcopy/internal/catalog"
	"github.com/YusufDrymz/lastcopy/internal/check"
	"github.com/YusufDrymz/lastcopy/internal/report"
)

func rememberCmd(ctx context.Context, store *catalog.Store, args []string) (int, error) {
	fs := flag.NewFlagSet("lastcopy remember", flag.ContinueOnError)
	name := fs.String("name", "", "what you call this drive, for example the label on the case")
	paths, err := parseMixed(fs, args)
	if err != nil {
		return exitError, err
	}
	if len(paths) != 1 {
		return exitError, errors.New("name one drive or folder to remember")
	}
	p := &check.Progress{}
	stop := showProgress(func() string { return checkLine(p.Snapshot()) })
	d, err := check.New(store).Remember(ctx, paths[0], *name, p)
	stop()
	if err != nil {
		return exitError, err
	}
	fmt.Printf("Remembered %s: %d files, %s.\n", d.Name, d.Files, report.Bytes(d.Bytes))
	if d.Skipped > 0 {
		fmt.Printf("%d items could not be read and will not be vouched for.\n", d.Skipped)
	}
	return exitSafe, nil
}

func drivesCmd(ctx context.Context, store *catalog.Store, _ []string) (int, error) {
	drives, err := store.Drives(ctx)
	if err != nil {
		return exitError, err
	}
	if len(drives) == 0 {
		fmt.Println(`No drives yet. Plug one in and run "lastcopy remember /path/to/drive".`)
		return exitSafe, nil
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "ID\tNAME\tFILES\tSIZE\tLAST SEEN")
	for _, d := range drives {
		fmt.Fprintf(w, "%d\t%s\t%d\t%s\t%s\n", d.ID, d.Name, d.Files, report.Bytes(d.Bytes), d.ScannedAt.Format("2006-01-02"))
	}
	return exitSafe, w.Flush()
}

func forgetCmd(ctx context.Context, store *catalog.Store, args []string) (int, error) {
	if len(args) != 1 {
		return exitError, errors.New("give the ID of one drive, see \"lastcopy drives\"")
	}
	id, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil {
		return exitError, fmt.Errorf("%q is not a drive ID", args[0])
	}
	if err := store.Forget(ctx, id); err != nil {
		return exitError, err
	}
	return exitSafe, nil
}
