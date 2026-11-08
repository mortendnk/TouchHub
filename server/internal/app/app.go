// Package app wires the server components from a configuration. Both
// touchhubd and touchhub-cli use it so they share data and behaviour.
package app

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/mdegn/touchhub/server/internal/api"
	"github.com/mdegn/touchhub/server/internal/cloudemu"
	"github.com/mdegn/touchhub/server/internal/config"
	"github.com/mdegn/touchhub/server/internal/media"
	"github.com/mdegn/touchhub/server/internal/migrate"
	"github.com/mdegn/touchhub/server/internal/store"
	"github.com/mdegn/touchhub/server/internal/version"
)

// App holds the wired components.
type App struct {
	Config    config.Config
	PublicURL string
	Log       *slog.Logger
	Store     *store.Store
	Cloud     *cloudemu.Emulator
	Engine    *migrate.Engine
	Streams   *media.StreamProxy
}

// NewLogger builds the slog logger from the config.
func NewLogger(cfg config.Config) *slog.Logger {
	var lvl slog.Level

	switch strings.ToLower(cfg.Log.Level) {
	case "debug":
		lvl = slog.LevelDebug
	case "warn":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	}

	opts := &slog.HandlerOptions{Level: lvl}
	if cfg.Log.JSON {
		return slog.New(slog.NewJSONHandler(os.Stderr, opts))
	}

	return slog.New(slog.NewTextHandler(os.Stderr, opts))
}

// New opens the store and builds every component.
func New(cfg config.Config, log *slog.Logger) (*App, error) {
	if log == nil {
		log = NewLogger(cfg)
	}

	public, err := cfg.ResolvePublicURL()
	if err != nil {
		return nil, err
	}

	st, err := store.Open(filepath.Join(cfg.DataDir, "touchhub.db"))
	if err != nil {
		return nil, err
	}

	emu, err := cloudemu.New(cloudemu.Options{
		PublicURL: public, DataDir: cfg.DataDir, FirmwareDir: cfg.SWUpdate.FirmwareDir, Store: st, Logger: log,
	})
	if err != nil {
		_ = st.Close()
		return nil, err
	}

	return &App{
		Config: cfg, PublicURL: public, Log: log, Store: st, Cloud: emu,
		Engine:  &migrate.Engine{Store: st, BaseURL: public, BackupDir: filepath.Join(cfg.DataDir, "backups"), Log: log},
		Streams: &media.StreamProxy{Store: st, FFmpeg: cfg.Media.FFmpeg, Log: log.With("component", "stream")},
	}, nil
}

// Close releases resources.
func (a *App) Close() error { return a.Store.Close() }

// Router returns the HTTP handler of touchhubd.
func (a *App) Router() http.Handler {
	r := chi.NewRouter()

	r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok", "version": version.Version, "public_url": a.PublicURL})
	})

	(&api.Server{Store: a.Store, Engine: a.Engine, Log: a.Log}).Mount(r)
	a.Streams.Mount(r)
	a.Cloud.Mount(r)

	return r
}
