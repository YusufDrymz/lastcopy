// lastcopy tells you which files would be lost if you erased a drive.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"

	"github.com/YusufDrymz/lastcopy/internal/catalog"
)

var version = "dev"

// Exit codes are part of the interface: scripts decide on them.
const (
	exitSafe      = 0
	exitNotSafe   = 1
	exitUncertain = 2
	exitError     = 3
)

const usage = `Find the files that exist nowhere else before you erase a drive.

Usage:
  lastcopy                          open the app in your browser
  lastcopy check DRIVE PLACE...     look for copies of DRIVE's files in PLACE...
  lastcopy remember DRIVE           catalog a drive so it can vouch for files later
  lastcopy drives                   list remembered drives
  lastcopy forget ID                drop a remembered drive
  lastcopy version

DRIVE and PLACE are folders or mounted drives. A PLACE can also be a zip or
tar file such as a Google Takeout download. Run "lastcopy COMMAND -h" for options.

Exit codes of check: 0 safe to erase, 1 some files exist only there,
2 could not be confirmed, 3 error.
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	code, err := run(ctx, os.Args[1:])
	if err != nil && !errors.Is(err, flag.ErrHelp) {
		if errors.Is(err, context.Canceled) {
			err = errors.New("stopped")
		}
		fmt.Fprintln(os.Stderr, "lastcopy:", err)
	}
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string) (int, error) {
	cmd := "open"
	if len(args) > 0 && args[0] != "" && args[0][0] != '-' {
		cmd, args = args[0], args[1:]
	}
	commands := map[string]func(context.Context, *catalog.Store, []string) (int, error){
		"open": openApp, "check": checkCmd, "remember": rememberCmd, "drives": drivesCmd, "forget": forgetCmd,
	}
	if len(args) > 0 && cmd == "open" && (args[0] == "-h" || args[0] == "--help" || args[0] == "-help") {
		cmd = "help"
	}
	switch cmd {
	case "help":
		fmt.Print(usage)
		return exitSafe, nil
	case "version":
		fmt.Println("lastcopy", buildVersion())
		return exitSafe, nil
	}
	do, ok := commands[cmd]
	if !ok {
		fmt.Fprint(os.Stderr, usage)
		return exitError, fmt.Errorf("unknown command %q", cmd)
	}

	path, err := catalog.DefaultPath()
	if err != nil {
		return exitError, err
	}
	store, err := catalog.Open(path)
	if err != nil {
		return exitError, err
	}
	defer store.Close()
	return do(ctx, store, args)
}

func buildVersion() string {
	if version != "dev" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return version
}
