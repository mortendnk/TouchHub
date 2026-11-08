package automation

import (
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/mortendnk/touchhub/server/internal/store"
)

// Scheduler fires sleep timers and alarms.
type Scheduler struct {
	Store    *store.Store
	Runner   *Runner
	Location *time.Location // time zone for alarms, default time.Local
	Log      *slog.Logger
	Now      func() time.Time // tests
}

func (s *Scheduler) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}

	return time.Now()
}

func (s *Scheduler) loc() *time.Location {
	if s.Location != nil {
		return s.Location
	}

	return time.Local
}

// Run checks the timers every 15 seconds until ctx ends.
func (s *Scheduler) Run(ctx context.Context) {
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()

	for {
		s.Tick(ctx)

		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Tick fires everything that is due.
func (s *Scheduler) Tick(ctx context.Context) {
	list, err := s.Store.ListTimers(ctx)
	if err != nil {
		return
	}

	now := s.now().In(s.loc())

	for _, t := range list {
		if !t.Enabled {
			continue
		}

		switch t.Kind {
		case "sleep":
			if t.At != nil && !now.Before(*t.At) {
				s.fire(ctx, t, store.SceneAction{DeviceID: t.DeviceID, Power: boolPtr(false)})
				_ = s.Store.DeleteTimer(ctx, t.ID)
			}
		case "alarm":
			if s.due(t, now) {
				_ = s.Store.MarkTimerFired(ctx, t.ID, now)
				s.fire(ctx, t, store.SceneAction{DeviceID: t.DeviceID, Power: boolPtr(true), Preset: t.Preset, StationID: t.StationID, Volume: t.Volume})
			}
		}
	}
}

// due reports whether an alarm should ring now: right weekday, its minute
// has come within the last 10 minutes, and it has not rung today.
func (s *Scheduler) due(t store.Timer, now time.Time) bool {
	wd := int(now.Weekday())
	if wd == 0 {
		wd = 7
	}

	if len(t.Days) > 0 && !slices.Contains(t.Days, wd) {
		return false
	}

	at, err := time.ParseInLocation("15:04", t.Time, now.Location())
	if err != nil {
		return false
	}

	ring := time.Date(now.Year(), now.Month(), now.Day(), at.Hour(), at.Minute(), 0, 0, now.Location())
	if now.Before(ring) || now.Sub(ring) > 10*time.Minute {
		return false
	}

	return t.LastFired == nil || t.LastFired.In(now.Location()).Before(ring)
}

func (s *Scheduler) fire(ctx context.Context, t store.Timer, a store.SceneAction) {
	steps := s.Runner.Run(ctx, store.Scene{Name: t.Kind, Actions: []store.SceneAction{a}})
	if s.Log != nil {
		for _, st := range steps {
			s.Log.Info("timer fired", "kind", t.Kind, "device", st.DeviceID, "ok", st.OK, "detail", st.Detail)
		}
	}
}

func boolPtr(b bool) *bool { return &b }
