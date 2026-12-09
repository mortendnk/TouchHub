// Package app wires the server components from a configuration. Both
// touchhubd and touchhub-cli use it so they share data and behaviour.
package app

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/mortendnk/touchhub/server/internal/api"
	"github.com/mortendnk/touchhub/server/internal/automation"
	"github.com/mortendnk/touchhub/server/internal/cloudemu"
	"github.com/mortendnk/touchhub/server/internal/config"
	"github.com/mortendnk/touchhub/server/internal/devices"
	"github.com/mortendnk/touchhub/server/internal/events"
	"github.com/mortendnk/touchhub/server/internal/library"
	"github.com/mortendnk/touchhub/server/internal/media"
	"github.com/mortendnk/touchhub/server/internal/migrate"
	"github.com/mortendnk/touchhub/server/internal/safety"
	"github.com/mortendnk/touchhub/server/internal/store"
	"github.com/mortendnk/touchhub/server/internal/version"
	"github.com/mortendnk/touchhub/server/web"
)

// App holds the wired components.
type App struct {
	Config    config.Config
	PublicURL string
	Log       *slog.Logger
	Logs      *LogBuffer
	Store     *store.Store
	Hub       *events.Hub
	Cloud     *cloudemu.Emulator
	Engine    *migrate.Engine
	Streams   *media.StreamProxy
	Radio     *media.RadioBrowser
	Devices   *devices.Manager
	Scenes    *automation.Runner
	Backups   *automation.Backups
	Safety    *safety.Guard
	Library   *library.Library
	Player    *library.Player
	Hooks     *automation.Notifier
	Started   time.Time
}

// NewLogger builds the slog logger from the config.
func NewLogger(cfg config.Config) *slog.Logger {
	return slog.New(baseHandler(cfg))
}

func baseHandler(cfg config.Config) slog.Handler {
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
		return slog.NewJSONHandler(os.Stderr, opts)
	}

	return slog.NewTextHandler(os.Stderr, opts)
}

// New opens the store and builds every component. A nil logger means: log
// to stderr per config and keep recent records for /system/logs.
func New(cfg config.Config, log *slog.Logger) (*App, error) {
	logs := NewLogBuffer(1000)
	if log == nil {
		log = slog.New(&teeHandler{next: baseHandler(cfg), buf: logs})
	}

	public, err := cfg.ResolvePublicURL()
	if err != nil {
		return nil, err
	}

	// A DNS name in public_url has to point at this server, or migrated
	// speakers lose it. Warn only: the name may resolve once the network is up.
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if c := config.CheckAddress(ctx, net.DefaultResolver, public, nil); c.IsName && !c.Local {
			log.Warn("public_url name does not resolve to this server", "url", public, "resolves", c.Resolves, "addrs", c.Addrs)
		}
	}()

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

	hub := events.NewHub()
	titles := &media.TitleBoard{}
	titles.OnChange = func(stationID, title string) {
		hub.Publish(events.Event{Type: events.TypeStreamTitle, Data: map[string]string{"station_id": stationID, "title": title}})
	}

	a := &App{
		Config: cfg, PublicURL: public, Log: log, Logs: logs, Store: st, Hub: hub, Cloud: emu,
		Engine:  &migrate.Engine{Store: st, BaseURL: public, BackupDir: filepath.Join(cfg.DataDir, "backups"), Log: log},
		Streams: &media.StreamProxy{Store: st, FFmpeg: cfg.Media.FFmpeg, Log: log.With("component", "stream"), Titles: titles},
		Radio:   &media.RadioBrowser{},
		Started: time.Now(),
	}

	a.Devices = &devices.Manager{
		Store: st, Hub: hub, Log: log.With("component", "devices"), OwnBases: []string{public}, Titles: titles,
		DiscoverInterval: time.Duration(cfg.Discovery.IntervalSeconds) * time.Second,
		Discover:         devices.DiscoverOptions{SSDP: true, MDNS: true, Hosts: cfg.Discovery.Hosts},
	}
	if cfg.Discovery.Disabled {
		a.Devices.DiscoverInterval = -1
	}

	a.Safety = &safety.Guard{
		Store: st, Location: cfg.Location(), MaxVolume: cfg.Safety.MaxVolume, MaxVolumeStep: cfg.Safety.MaxVolumeStep,
		Log: log.With("component", "safety"),
	}
	a.Devices.Safety = a.Safety
	a.Devices.StartVolume = func(ctx context.Context, id string) int {
		v, _ := st.GetSetting(ctx, "start_volume."+id)
		n, _ := strconv.Atoi(v)

		return n
	}
	a.Scenes = &automation.Runner{Devices: a.Devices, Store: st, PublicURL: public, Safety: a.Safety, Log: log}
	secret, err := librarySecret(context.Background(), st)
	if err != nil {
		return nil, err
	}

	a.Library = &library.Library{Local: &library.Local{Dir: cfg.Library.Dir, PublicURL: public, Secret: secret}}
	if cfg.Library.DLNADisabled {
		a.Library.Search = func(context.Context) ([]library.Server, error) { return nil, nil }
	}

	a.Hooks = &automation.Notifier{Store: st, Hub: hub, Log: log.With("component", "webhooks")}
	a.Player = &library.Player{Devices: a.Devices, Log: log.With("component", "queue")}

	a.Backups = &automation.Backups{Store: st, DataDir: cfg.DataDir, Log: log.With("component", "backup")}

	// A new ICY title changes now playing of every speaker on that station.
	prev := titles.OnChange
	titles.OnChange = func(stationID, title string) {
		prev(stationID, title)

		for _, d := range a.Devices.List() {
			if d.NowPlaying != nil && d.NowPlaying.StationID == stationID {
				a.Devices.Refresh(d.DeviceID)
			}
		}
	}

	return a, nil
}

// Start runs the background services (device tracking, discovery, group
// keeper) until ctx ends. The CLI does not call it.
func (a *App) Start(ctx context.Context) error {
	if err := a.Devices.Start(ctx); err != nil {
		return err
	}

	go a.Devices.KeepGroups(ctx, 30*time.Second)
	go (&automation.Scheduler{Store: a.Store, Runner: a.Scenes, Location: a.Config.Location(), Log: a.Log.With("component", "timers")}).Run(ctx)
	go a.Backups.Nightly(ctx, a.Config.Location())
	go a.Hooks.Run(ctx)

	return nil
}

// Close releases resources.
func (a *App) Close() error { return a.Store.Close() }

// Router returns the HTTP handler of touchhubd.
func (a *App) Router() http.Handler {
	r := chi.NewRouter()
	r.Use(securityHeaders)

	r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok", "version": version.Version, "public_url": a.PublicURL})
	})

	(&api.Server{
		Scenes: a.Scenes, Backups: a.Backups,
		Store: a.Store, Engine: a.Engine, Devices: a.Devices, Hub: a.Hub, Radio: a.Radio, Streams: a.Streams,
		PublicURL: a.PublicURL, ArtDir: filepath.Join(a.Config.DataDir, "art"), Logs: a.Logs,
		Version: version.String(), Started: a.Started, Log: a.Log,
		Safety:  a.Safety,
		Library: a.Library, Player: a.Player, Hooks: a.Hooks, MaxUploadBytes: int64(a.Config.Library.MaxUploadMB) << 20,
		TuneIn: a.tuneIn(), FFmpeg: a.Config.Media.FFmpeg, FirmwareDir: a.Config.SWUpdate.FirmwareDir,
		Metrics: a.Config.Metrics.Enabled, MetricsPublic: a.Config.Metrics.Public,
	}).Mount(r)
	a.Streams.Mount(r)
	// Fetched by speakers for announcements; they cannot send an API key.
	r.Get(media.ChimePath, media.ServeChime)
	r.Get(media.ChimeMP3Path, media.ServeChimeMP3(a.Config.Media.FFmpeg))
	// Signed track links for the speakers (no API key possible).
	r.Get(library.TrackPath+"*", a.Library.Local.ServeTrack)
	a.Cloud.Mount(r)

	r.NotFound(web.Handler().ServeHTTP)

	return r
}

// securityHeaders sets headers for the web UI; speakers ignore them.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("X-Frame-Options", "DENY")

		next.ServeHTTP(w, r)
	})
}

func (a *App) tuneIn() *media.TuneIn {
	if a.Config.Media.TuneInDisabled {
		return nil
	}

	return &media.TuneIn{}
}

// librarySecret is the key for signed track links, created once.
func librarySecret(ctx context.Context, st *store.Store) ([]byte, error) {
	if v, err := st.GetSetting(ctx, "library_secret"); err == nil && len(v) == 64 {
		if b, err := hex.DecodeString(v); err == nil {
			return b, nil
		}
	}

	b := library.NewSecret()
	if err := st.SetSetting(ctx, "library_secret", hex.EncodeToString(b)); err != nil {
		return nil, err
	}

	return b, nil
}
