package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/YusufDrymz/lastcopy/internal/catalog"
	"github.com/YusufDrymz/lastcopy/internal/server"
	"github.com/YusufDrymz/lastcopy/web"
)

func openApp(ctx context.Context, store *catalog.Store, args []string) (int, error) {
	fs := flag.NewFlagSet("lastcopy", flag.ContinueOnError)
	port := fs.Int("port", 0, "port to listen on, any free one by default")
	noBrowser := fs.Bool("no-browser", false, "only print the address")
	if err := fs.Parse(args); err != nil {
		return exitError, err
	}

	l, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(*port)))
	if err != nil {
		return exitError, err
	}
	ctx, quit := context.WithCancel(ctx)
	defer quit()
	app := server.New(store, web.Files, buildVersion(), quit)
	srv := &http.Server{Handler: app.Handler(), ReadHeaderTimeout: 10 * time.Second}

	served := make(chan error, 1)
	go func() { served <- srv.Serve(l) }()

	url := app.URL(l.Addr())
	fmt.Printf("lastcopy is running at %s\nPress Ctrl+C to stop.\n", url)
	if !*noBrowser {
		if err := server.OpenBrowser(url); err != nil {
			fmt.Println("Could not open a browser. Open the address above yourself.")
		}
	}

	select {
	case err := <-served:
		return exitError, err
	case <-ctx.Done():
	}
	bye, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := srv.Shutdown(bye); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return exitError, err
	}
	return exitSafe, nil
}
