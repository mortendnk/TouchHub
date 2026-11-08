package api

import (
	"errors"
	"net/http"
	"path/filepath"
	"regexp"
	"time"

	"github.com/mortendnk/touchhub/server/internal/store"
)

var alarmTime = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

func (s *Server) listTimers(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListTimers(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}

	writeJSON(w, http.StatusOK, list)
}

func (s *Server) createTimer(w http.ResponseWriter, r *http.Request) {
	var t store.Timer
	if !decodeBody(w, r, &t) {
		return
	}

	if _, err := s.Devices.Get(t.DeviceID); err != nil {
		writeErr(w, err)
		return
	}

	switch t.Kind {
	case "sleep":
		if t.At == nil || t.At.Before(time.Now()) || time.Until(*t.At) > 24*time.Hour {
			writeError(w, http.StatusBadRequest, errors.New("sleep timers need `at` within the next 24 hours"))
			return
		}
	case "alarm":
		if !alarmTime.MatchString(t.Time) {
			writeError(w, http.StatusBadRequest, errors.New("alarms need `time` as HH:MM"))
			return
		}

		for _, d := range t.Days {
			if d < 1 || d > 7 {
				writeError(w, http.StatusBadRequest, errors.New("days are 1 (Monday) to 7 (Sunday)"))
				return
			}
		}

		if t.Preset == 0 && t.StationID == "" {
			t.Preset = 1
		}

		if t.Preset < 0 || t.Preset > 6 || (t.Volume != nil && (*t.Volume < 0 || *t.Volume > 100)) {
			writeError(w, http.StatusBadRequest, errors.New("preset must be 1 to 6 and volume 0 to 100"))
			return
		}
	default:
		writeError(w, http.StatusBadRequest, errors.New("kind must be sleep or alarm"))
		return
	}

	if t.Fade < 0 || t.Fade > 30 {
		writeError(w, http.StatusBadRequest, errors.New("fade must be 0 to 30 minutes"))
		return
	}

	t.Enabled = true

	id, err := s.Store.SaveTimer(r.Context(), t)
	if err != nil {
		writeErr(w, err)
		return
	}

	t.ID = id
	writeJSON(w, http.StatusCreated, t)
}

func (s *Server) deleteTimer(w http.ResponseWriter, r *http.Request) {
	id, err := intParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	if err := s.Store.DeleteTimer(r.Context(), id); err != nil {
		writeErr(w, err)
		return
	}

	ok(w)
}

func (s *Server) systemBackup(w http.ResponseWriter, r *http.Request) {
	if s.Backups == nil {
		writeError(w, http.StatusNotImplemented, errors.New("backups not configured"))
		return
	}

	path, err := s.Backups.Create(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	s.logger().Info("system backup", "path", path, "remote", clientAddr(r))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "file": filepath.Base(path)})
}

func (s *Server) systemBackups(w http.ResponseWriter, _ *http.Request) {
	if s.Backups == nil {
		writeJSON(w, http.StatusOK, []string{})
		return
	}

	list := s.Backups.List()
	if list == nil {
		list = []string{}
	}

	writeJSON(w, http.StatusOK, list)
}
