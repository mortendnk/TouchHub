package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/mortendnk/touchhub/server/internal/devices"
	"github.com/mortendnk/touchhub/server/internal/events"
	"github.com/mortendnk/touchhub/server/internal/migrate"
	"github.com/mortendnk/touchhub/server/internal/store"
)

// MigrationRequest is the body of the migration endpoints.
type MigrationRequest struct {
	Host       string                  `json:"host"`
	TelnetPort int                     `json:"telnet_port,omitempty"`
	SSHPort    int                     `json:"ssh_port,omitempty"`
	Options    *migrate.MigrateOptions `json:"options,omitempty"`
	Revert     *migrate.RevertOptions  `json:"revert,omitempty"`
	// For /migration/presets: backup to restore from (0 = latest
	// pre-migration) and whether occupied slots are overwritten.
	BackupID  int64 `json:"backup_id,omitempty"`
	Overwrite bool  `json:"overwrite,omitempty"`
}

func (s *Server) parseMigration(w http.ResponseWriter, r *http.Request) (MigrationRequest, devices.Endpoint, bool) {
	var req MigrationRequest
	if !decodeBody(w, r, &req) {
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
	_, ep, ok := s.parseMigration(w, r)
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
	req, ep, ok := s.parseMigration(w, r)
	if !ok {
		return
	}

	opts := migrate.DefaultMigrateOptions()
	if req.Options != nil {
		opts = *req.Options
	}

	// A migration must not be cut short because the client went away.
	ctx := context.WithoutCancel(r.Context())

	res, err := s.Engine.Migrate(ctx, ep, opts)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}

	s.afterMigration(ctx, ep, res)
	writeJSON(w, http.StatusOK, res)
}

// afterMigration makes the device manager pick up the changed device.
func (s *Server) afterMigration(ctx context.Context, ep devices.Endpoint, res *migrate.Result) {
	if s.Devices != nil {
		if st, err := s.Devices.Add(ctx, ep.String()); err == nil {
			s.Hub.Publish(events.Event{Type: events.TypeMigration, DeviceID: st.DeviceID, Data: map[string]any{"status": res.Status, "run_id": res.RunID}})
			return
		}
	}

	s.Hub.Publish(events.Event{Type: events.TypeMigration, Data: map[string]any{"status": res.Status, "run_id": res.RunID}})
}

func (s *Server) migrationVerify(w http.ResponseWriter, r *http.Request) {
	_, ep, ok := s.parseMigration(w, r)
	if !ok {
		return
	}

	writeJSON(w, http.StatusOK, s.Engine.Verify(r.Context(), ep))
}

func (s *Server) migrationRevert(w http.ResponseWriter, r *http.Request) {
	req, ep, ok := s.parseMigration(w, r)
	if !ok {
		return
	}

	if req.Revert == nil {
		writeError(w, http.StatusBadRequest, errors.New("revert options required"))
		return
	}

	ctx := context.WithoutCancel(r.Context())

	res, err := s.Engine.Revert(ctx, ep, *req.Revert)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}

	s.afterMigration(ctx, ep, res)
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) migrationRun(w http.ResponseWriter, r *http.Request) {
	id, err := intParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	run, err := s.Store.GetRun(r.Context(), id)
	if err != nil {
		writeErr(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(run.Result))
}

// BackupInfo lists a backup without its (large) snapshot.
type BackupInfo struct {
	ID        int64  `json:"id"`
	DeviceID  string `json:"device_id"`
	Reason    string `json:"reason"`
	Path      string `json:"path"`
	CreatedAt string `json:"created_at"`
}

func (s *Server) listBackups(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListBackups(r.Context(), r.URL.Query().Get("device_id"))
	if err != nil {
		writeErr(w, err)
		return
	}

	out := make([]BackupInfo, 0, len(list))
	for _, b := range list {
		out = append(out, backupInfo(b))
	}

	writeJSON(w, http.StatusOK, out)
}

func backupInfo(b store.Backup) BackupInfo {
	return BackupInfo{ID: b.ID, DeviceID: b.DeviceID, Reason: b.Reason, Path: b.Path, CreatedAt: b.CreatedAt.UTC().Format("2006-01-02T15:04:05Z")}
}

func (s *Server) migrationPresets(w http.ResponseWriter, r *http.Request) {
	req, ep, ok := s.parseMigration(w, r)
	if !ok {
		return
	}

	res, err := s.Engine.RestorePresets(r.Context(), ep, req.BackupID, req.Overwrite)
	if err != nil {
		writeErr(w, err)
		return
	}

	if s.Devices != nil {
		s.Devices.Refresh(res.DeviceID)
	}

	writeJSON(w, http.StatusOK, res)
}
