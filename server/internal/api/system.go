package api

import (
	"net/http"
	"strconv"
	"time"
)

// Health is the system overview.
type Health struct {
	Status        string `json:"status"`
	Version       string `json:"version"`
	PublicURL     string `json:"public_url"`
	UptimeSeconds int64  `json:"uptime_seconds"`
	Devices       int    `json:"devices"`
	DevicesOnline int    `json:"devices_online"`
	Clients       int    `json:"event_clients"`
}

func (s *Server) systemHealth(w http.ResponseWriter, _ *http.Request) {
	h := Health{Status: "ok", Version: s.Version, PublicURL: s.PublicURL, Clients: s.Hub.Subscribers()}
	if !s.Started.IsZero() {
		h.UptimeSeconds = int64(time.Since(s.Started).Seconds())
	}

	for _, d := range s.Devices.List() {
		h.Devices++
		if d.Online {
			h.DevicesOnline++
		}
	}

	writeJSON(w, http.StatusOK, h)
}

func (s *Server) systemLogs(w http.ResponseWriter, r *http.Request) {
	n, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if n <= 0 || n > 1000 {
		n = 200
	}

	if s.Logs == nil {
		writeJSON(w, http.StatusOK, []LogEntry{})
		return
	}

	writeJSON(w, http.StatusOK, s.Logs.Recent(n))
}
