// Command travelhub serves the demo: "travelhub" runs the site, "travelhub health" checks it (for the image, which has no shell).
package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/nathannfs/travel-hub/internal/demo"
	"github.com/nathannfs/travel-hub/internal/web"
)

var limits = demo.Limits{Copies: 50, PerIP: 10, Idle: 30 * time.Minute, Evicting: 5 * time.Minute}

func main() {
	addr := cmp.Or(os.Getenv("TRAVELHUB_ADDR"), "127.0.0.1:8080")
	run := func() error { return serve(addr) }
	if len(os.Args) > 1 && os.Args[1] == "health" {
		run = func() error { return checkHealth(addr) }
	}
	if err := run(); err != nil {
		slog.Error("travelhub", "err", err)
		os.Exit(1)
	}
}

func serve(addr string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pool, err := demo.NewPool(os.TempDir(), limits, time.Now)
	if err != nil {
		return err
	}
	defer pool.Close()
	go purge(ctx, pool)

	srv := &http.Server{
		Addr:              addr,
		Handler:           web.New(web.Config{Pool: pool, Now: time.Now, Secure: os.Getenv("TRAVELHUB_INSECURE") == ""}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	failed := make(chan error, 1)
	go func() {
		slog.Info("site up", "addr", addr)
		failed <- srv.ListenAndServe()
	}()
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	end, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(end); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func purge(ctx context.Context, pool *demo.Pool) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if n := pool.Purge(); n > 0 {
				slog.Info("copies deleted", "expired", n, "live", pool.Len())
			}
		}
	}
}

func checkHealth(addr string) error {
	if strings.HasPrefix(addr, ":") {
		addr = "127.0.0.1" + addr
	}
	c := http.Client{Timeout: 3 * time.Second}
	resp, err := c.Get("http://" + addr + "/health")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("health answered %d", resp.StatusCode)
	}
	return nil
}
