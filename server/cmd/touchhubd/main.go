// Command touchhubd is the TouchHub server daemon. It replaces the Bose
// SoundTouch cloud, manages devices and serves the API and web UI.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mortendnk/touchhub/server/internal/api"
	"github.com/mortendnk/touchhub/server/internal/app"
	"github.com/mortendnk/touchhub/server/internal/config"
	"github.com/mortendnk/touchhub/server/internal/version"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "touchhubd:", err)
		os.Exit(1)
	}
}

func run() error {
	cfgPath := flag.String("config", "/etc/touchhub/config.yaml", "configuration file")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println(version.String())
		return nil
	}

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		return err
	}

	a, err := app.New(cfg, nil)
	if err != nil {
		return err
	}
	defer a.Close()

	if _, err := api.EnsureAPIKey(context.Background(), a.Store); err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := a.Start(ctx); err != nil {
		return err
	}

	// No Read/WriteTimeout: streams and the events WebSocket are long-lived
	// (a read deadline would also stick to hijacked WebSocket connections).
	srv := &http.Server{
		Addr: cfg.Listen, Handler: a.Router(),
		ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute,
		MaxHeaderBytes: 64 << 10,
	}

	go func() {
		<-ctx.Done()

		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		_ = srv.Shutdown(shutdownCtx)
	}()

	a.Log.Info("touchhubd starting", "listen", cfg.Listen, "public_url", a.PublicURL, "data_dir", cfg.DataDir, "version", version.String())

	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}

	return nil
}
