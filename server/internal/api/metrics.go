package api

import (
	"fmt"
	"net/http"
	"runtime"
	"sort"
	"strings"
	"time"
)

// metrics serves a small Prometheus text exposition. It needs an API key
// (Prometheus: `authorization: {credentials: <key>}`) unless MetricsPublic.
func (s *Server) metrics(w http.ResponseWriter, r *http.Request) {
	if !s.MetricsPublic {
		kind, err := s.authenticate(r)
		if err != nil || kind == authNone {
			writeError(w, http.StatusUnauthorized, fmt.Errorf("missing or wrong API key"))
			return
		}
	}

	var b strings.Builder

	gauge := func(name, help string, v float64) {
		fmt.Fprintf(&b, "# HELP %s %s\n# TYPE %s gauge\n%s %g\n", name, help, name, name, v)
	}

	online, total := 0, 0

	for _, d := range s.Devices.List() {
		total++
		if d.Online {
			online++
		}
	}

	gauge("touchhub_devices", "Known speakers.", float64(total))
	gauge("touchhub_devices_online", "Speakers answering on their API.", float64(online))
	gauge("touchhub_event_clients", "Connected /api/v1/events clients.", float64(s.Hub.Subscribers()))
	gauge("touchhub_goroutines", "Goroutines of touchhubd.", float64(runtime.NumGoroutine()))

	if !s.Started.IsZero() {
		gauge("touchhub_uptime_seconds", "Seconds since touchhubd started.", time.Since(s.Started).Seconds())
	}

	if counters, err := s.Store.Counters(r.Context()); err == nil && len(counters) > 0 {
		names := make([]string, 0, len(counters))
		for n := range counters {
			names = append(names, n)
		}

		sort.Strings(names)

		b.WriteString("# HELP touchhub_cloud_requests_total Requests of the speakers to the emulated cloud, by kind.\n# TYPE touchhub_cloud_requests_total counter\n")

		for _, n := range names {
			fmt.Fprintf(&b, "touchhub_cloud_requests_total{kind=%q} %d\n", n, counters[n])
		}
	}

	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	_, _ = w.Write([]byte(b.String()))
}
