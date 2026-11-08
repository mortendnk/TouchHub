// Package api is the public JSON API under /api/v1. Write access requires
// the API key (header X-API-Key or "Authorization: Bearer <key>"); the key
// is generated on first start and stored in the settings table.
package api

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/mdegn/touchhub/server/internal/devices"
	"github.com/mdegn/touchhub/server/internal/migrate"
	"github.com/mdegn/touchhub/server/internal/store"
)

// SettingAPIKey is the settings key holding the API key.
const SettingAPIKey = "api.key"

// EnsureAPIKey returns the API key, creating it on first use.
func EnsureAPIKey(ctx context.Context, st *store.Store) (string, error) {
	if k, err := st.GetSetting(ctx, SettingAPIKey); err == nil && k != "" {
		return k, nil
	}

	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}

	k := "th_" + hex.EncodeToString(b)

	return k, st.SetSetting(ctx, SettingAPIKey, k)
}

// Server serves /api/v1.
type Server struct {
	Store  *store.Store
	Engine *migrate.Engine
	Log    *slog.Logger
}

// Mount registers the routes.
func (s *Server) Mount(r chi.Router) {
	r.Route("/api/v1", func(r chi.Router) {
		r.Use(s.auth)
		r.Get("/devices", s.listDevices)
		r.Post("/migration/scan", s.migrationScan)
		r.Post("/migration/start", s.migrationStart)
		r.Post("/migration/verify", s.migrationVerify)
		r.Post("/migration/revert", s.migrationRevert)
		r.Get("/migration/runs/{id}", s.migrationRun)
	})
}

func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key, err := EnsureAPIKey(r.Context(), s.Store)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}

		got := r.Header.Get("X-API-Key")
		if got == "" {
			got = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		}

		if subtle.ConstantTimeCompare([]byte(got), []byte(key)) != 1 {
			writeError(w, http.StatusUnauthorized, errors.New("missing or wrong API key"))
			return
		}

		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func (s *Server) listDevices(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListDevices(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	writeJSON(w, http.StatusOK, list)
}

// MigrationRequest is the body of the migration endpoints.
type MigrationRequest struct {
	Host       string                  `json:"host"`
	TelnetPort int                     `json:"telnet_port,omitempty"`
	SSHPort    int                     `json:"ssh_port,omitempty"`
	Options    *migrate.MigrateOptions `json:"options,omitempty"`
	Revert     *migrate.RevertOptions  `json:"revert,omitempty"`
}

func (s *Server) parse(w http.ResponseWriter, r *http.Request) (MigrationRequest, devices.Endpoint, bool) {
	var req MigrationRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return req, devices.Endpoint{}, false
	}

	ep, err := devices.ParseEndpoint(req.Host)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return req, ep, false
	}

	if req.TelnetPort > 0 {
		ep.TelnetPort = req.TelnetPort
	}

	if req.SSHPort > 0 {
		ep.SSHPort = req.SSHPort
	}

	return req, ep, true
}

func (s *Server) migrationScan(w http.ResponseWriter, r *http.Request) {
	_, ep, ok := s.parse(w, r)
	if !ok {
		return
	}

	res, err := s.Engine.Scan(r.Context(), ep)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}

	writeJSON(w, http.StatusOK, res)
}

func (s *Server) migrationStart(w http.ResponseWriter, r *http.Request) {
	req, ep, ok := s.parse(w, r)
	if !ok {
		return
	}

	opts := migrate.DefaultMigrateOptions()
	if req.Options != nil {
		opts = *req.Options
	}

	// A migration must not be cut short because the client went away.
	res, err := s.Engine.Migrate(context.WithoutCancel(r.Context()), ep, opts)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}

	writeJSON(w, http.StatusOK, res)
}

func (s *Server) migrationVerify(w http.ResponseWriter, r *http.Request) {
	_, ep, ok := s.parse(w, r)
	if !ok {
		return
	}

	writeJSON(w, http.StatusOK, s.Engine.Verify(r.Context(), ep))
}

func (s *Server) migrationRevert(w http.ResponseWriter, r *http.Request) {
	req, ep, ok := s.parse(w, r)
	if !ok {
		return
	}

	if req.Revert == nil {
		writeError(w, http.StatusBadRequest, errors.New("revert options required"))
		return
	}

	res, err := s.Engine.Revert(context.WithoutCancel(r.Context()), ep, *req.Revert)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}

	writeJSON(w, http.StatusOK, res)
}

func (s *Server) migrationRun(w http.ResponseWriter, r *http.Request) {
	var id int64
	if err := json.Unmarshal([]byte(chi.URLParam(r, "id")), &id); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	run, err := s.Store.GetRun(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, err)
		return
	}

	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(run.Result))
}
