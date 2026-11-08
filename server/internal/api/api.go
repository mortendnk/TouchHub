// Package api is the public JSON API under /api/v1. Every route except the
// OpenAPI document and the login flow needs either an API key (header
// X-API-Key or "Authorization: Bearer <key>") or a web UI session cookie.
package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/mortendnk/touchhub/server/internal/automation"
	"github.com/mortendnk/touchhub/server/internal/devices"
	"github.com/mortendnk/touchhub/server/internal/events"
	"github.com/mortendnk/touchhub/server/internal/library"
	"github.com/mortendnk/touchhub/server/internal/media"
	"github.com/mortendnk/touchhub/server/internal/migrate"
	"github.com/mortendnk/touchhub/server/internal/safety"
	"github.com/mortendnk/touchhub/server/internal/store"
)

// LogSource returns recent log lines for /system/logs.
type LogSource interface {
	Recent(n int) []LogEntry
}

// LogEntry is one log record.
type LogEntry struct {
	Time    time.Time         `json:"time"`
	Level   string            `json:"level"`
	Message string            `json:"message"`
	Attrs   map[string]string `json:"attrs,omitempty"`
}

// Server serves /api/v1.
type Server struct {
	Store     *store.Store
	Engine    *migrate.Engine
	Scenes    *automation.Runner
	Backups   *automation.Backups
	Devices   *devices.Manager
	Hub       *events.Hub
	Radio     *media.RadioBrowser
	Streams   *media.StreamProxy
	PublicURL string
	ArtDir    string // cache for station logos
	Logs      LogSource
	Version   string
	Started   time.Time
	Log       *slog.Logger
	// Safety caps volumes: maximum, step limit and quiet hours.
	Safety *safety.Guard
	// Library and Player: music folder, DLNA servers and play queues.
	Library        *library.Library
	Player         *library.Player
	MaxUploadBytes int64
	// TuneIn resolves old TuneIn stations; nil disables it.
	TuneIn *media.TuneIn
	// FFmpeg converts the announcement gong to MP3.
	FFmpeg string
	// FirmwareDir holds .stu files for approved updates.
	FirmwareDir string
	// Metrics enables /metrics; MetricsPublic serves it without API key.
	Metrics       bool
	MetricsPublic bool
}

func (s *Server) logger() *slog.Logger {
	if s.Log == nil {
		return slog.Default()
	}

	return s.Log
}

// Mount registers the routes.
func (s *Server) Mount(r chi.Router) {
	if s.Metrics {
		r.Get("/metrics", s.metrics)
	}

	r.Route("/api/v1", func(r chi.Router) {
		// Public: the API description and the login flow.
		r.Get("/openapi.yaml", s.openAPI)
		r.Get("/auth/status", s.authStatus)
		r.Post("/auth/setup", s.authSetup)
		r.Post("/auth/login", s.authLogin)
		r.Post("/auth/logout", s.authLogout)

		r.Group(func(r chi.Router) {
			r.Use(s.auth)

			r.Post("/auth/password", s.authChangePassword)

			r.Get("/events", s.events)

			r.Get("/devices", s.listDevices)
			r.Post("/devices", s.addDevice)
			r.Post("/devices/discover", s.discoverDevices)
			r.Route("/devices/{id}", func(r chi.Router) {
				r.Get("/", s.getDevice)
				r.Delete("/", s.deleteDevice)
				r.Post("/refresh", s.refreshDevice)
				r.Post("/volume", s.setVolume)
				r.Post("/bass", s.setBass)
				r.Post("/key", s.sendKey)
				r.Post("/power", s.setPower)
				r.Post("/source", s.selectSource)
				r.Post("/name", s.setName)
				r.Post("/play", s.playStation)
				r.Get("/presets", s.listPresets)
				r.Put("/presets/{slot}", s.storePreset)
				r.Delete("/presets/{slot}", s.removePreset)
				r.Post("/presets/{slot}/play", s.playPreset)
				r.Post("/audio", s.setAudio)
				r.Post("/tone", s.setTone)
				r.Post("/levels", s.setLevels)
				r.Post("/cec", s.setCEC)
				r.Post("/hdmi", s.setHDMI)
				r.Get("/settings", s.getSettings)
				r.Patch("/settings", s.patchSettings)
				r.Post("/bluetooth", s.bluetooth)
				r.Get("/recents", s.listRecents)
				r.Post("/recents/play", s.playRecent)
				r.Post("/notify", s.notify)
				r.Post("/party", s.party)
				r.Post("/presets/copy", s.copyPresets)
				r.Post("/library/play", s.libraryPlay)
				r.Get("/queue", s.getQueue)
				r.Post("/queue", s.queueAction)
				r.Get("/stereo", s.getStereo)
				r.Post("/stereo", s.createStereo)
				r.Delete("/stereo", s.deleteStereo)
				r.Post("/wifi", s.setWiFi)
				r.Post("/factory-reset", s.factoryReset)
			})

			r.Get("/radio/search", s.radioSearch)
			r.Get("/stations", s.listStations)
			r.Post("/stations", s.saveStation)
			r.Get("/stations/{id}", s.getStation)
			r.Patch("/stations/{id}", s.updateStation)
			r.Delete("/stations/{id}", s.deleteStation)
			r.Get("/stations/{id}/art", s.stationArt)

			r.Get("/groups", s.listGroups)
			r.Post("/groups", s.createGroup)
			r.Put("/groups/{id}", s.updateGroup)
			r.Delete("/groups/{id}", s.deleteGroup)
			r.Post("/groups/{id}/apply", s.applyGroup)
			r.Post("/groups/{id}/dissolve", s.dissolveGroup)
			r.Post("/groups/{id}/volume", s.groupVolume)

			r.Get("/scenes", s.listScenes)
			r.Post("/scenes", s.createScene)
			r.Post("/scenes/tv-mode", s.createTVScene)
			r.Put("/scenes/{id}", s.updateScene)
			r.Delete("/scenes/{id}", s.deleteScene)
			r.Post("/scenes/{id}/run", s.runScene)

			r.Post("/migration/scan", s.migrationScan)
			r.Post("/migration/start", s.migrationStart)
			r.Post("/migration/verify", s.migrationVerify)
			r.Post("/migration/revert", s.migrationRevert)
			r.Post("/migration/presets", s.migrationPresets)
			r.Get("/migration/runs/{id}", s.migrationRun)
			r.Get("/backups", s.listBackups)

			r.Get("/timers", s.listTimers)
			r.Post("/timers", s.createTimer)
			r.Delete("/timers/{id}", s.deleteTimer)

			r.Get("/system/health", s.systemHealth)
			r.Get("/system/quiet-hours", s.getQuietHours)
			r.Post("/announce", s.announceMany)
			r.Get("/library/sources", s.librarySources)
			r.Get("/library/browse", s.libraryBrowse)
			r.Post("/library/upload", s.libraryUpload)
			r.Post("/library/folder", s.libraryFolder)
			r.Delete("/library/item", s.libraryDelete)
			r.Get("/firmware", s.firmwareState)
			r.Post("/firmware/approve", s.firmwareApprove)
			r.Delete("/firmware/{id}", s.firmwareRevoke)
			r.Put("/system/quiet-hours", s.putQuietHours)
			r.Post("/system/backup", s.systemBackup)
			r.Get("/system/backups", s.systemBackups)
			r.Get("/system/logs", s.systemLogs)
			r.Post("/system/apikey/rotate", s.rotateAdminKey)
			r.Get("/apikeys", s.listAPIKeys)
			r.Post("/apikeys", s.createAPIKey)
			r.Delete("/apikeys/{id}", s.deleteAPIKey)
		})
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

// writeErr maps known errors to status codes.
func writeErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound), errors.Is(err, devices.ErrUnknownDevice):
		writeError(w, http.StatusNotFound, err)
	case errors.Is(err, errBadRequest):
		writeError(w, http.StatusBadRequest, err)
	default:
		writeError(w, http.StatusBadGateway, err)
	}
}

var errBadRequest = errors.New("bad request")

func decodeBody(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return false
	}

	return true
}

func intParam(r *http.Request, name string) (int64, error) {
	return strconv.ParseInt(chi.URLParam(r, name), 10, 64)
}

func ok(w http.ResponseWriter) { writeJSON(w, http.StatusOK, map[string]bool{"ok": true}) }
