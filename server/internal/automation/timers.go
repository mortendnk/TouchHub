package automation

import (
	"context"
	"log/slog"
	"slices"
	"sync"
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
	// RampStep is how often a fade changes the volume (default 10s).
	RampStep time.Duration

	mu     sync.Mutex
	fading map[int64]bool // timers whose fade runs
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
				s.done(t.ID)
			} else if t.At != nil && t.Fade > 0 && !now.Before(t.At.Add(-time.Duration(t.Fade)*time.Minute)) && s.start(t.ID) {
				go s.fadeOut(ctx, t, now)
			}
		case "alarm":
			if s.due(t, now) {
				_ = s.Store.MarkTimerFired(ctx, t.ID, now)

				vol := t.Volume
				if t.Fade > 0 && vol != nil && *vol > fadeFloor {
					quiet := fadeFloor
					vol = &quiet
				}

				s.fire(ctx, t, store.SceneAction{DeviceID: t.DeviceID, Power: boolPtr(true), Preset: t.Preset, StationID: t.StationID, Volume: vol})

				if vol != t.Volume && s.start(t.ID) {
					go s.fadeIn(ctx, t, now)
				}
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

// fadeFloor is where a gentle alarm starts and a sleep fade ends.
const fadeFloor = 4

func (s *Scheduler) start(id int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.fading == nil {
		s.fading = map[int64]bool{}
	}

	if s.fading[id] {
		return false
	}

	s.fading[id] = true

	return true
}

func (s *Scheduler) done(id int64) {
	s.mu.Lock()
	delete(s.fading, id)
	s.mu.Unlock()
}

func (s *Scheduler) step() time.Duration {
	if s.RampStep > 0 {
		return s.RampStep
	}

	return 10 * time.Second
}

// fadeIn raises the volume of a ringing alarm from fadeFloor to its volume.
func (s *Scheduler) fadeIn(ctx context.Context, t store.Timer, begin time.Time) {
	defer s.done(t.ID)

	target := s.Runner.Safety.Limit(ctx, t.DeviceID, nil, *t.Volume)
	s.ramp(ctx, t, fadeFloor, target, begin, time.Duration(t.Fade)*time.Minute)
}

// fadeOut lowers the volume during the last minutes of a sleep timer.
func (s *Scheduler) fadeOut(ctx context.Context, t store.Timer, begin time.Time) {
	st, err := s.Runner.Devices.Get(t.DeviceID)
	if err != nil || st.Volume == nil || st.NowPlaying == nil || st.NowPlaying.Standby {
		return
	}

	left := t.At.Sub(begin)
	if left <= 0 {
		return
	}

	s.ramp(ctx, t, st.Volume.Level, min(st.Volume.Level, fadeFloor), begin, left)
}

// ramp moves the volume linearly. It stops when the speaker goes to
// standby or someone changes the volume by hand.
func (s *Scheduler) ramp(ctx context.Context, t store.Timer, from, to int, begin time.Time, dur time.Duration) {
	c, err := s.Runner.Devices.Client(t.DeviceID)
	if err != nil || dur <= 0 || from == to {
		return
	}

	last := from

	tick := time.NewTicker(s.step())
	defer tick.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}

		if st, err := s.Runner.Devices.RefreshNow(ctx, t.DeviceID); err != nil || st.NowPlaying == nil || st.NowPlaying.Standby ||
			st.Volume == nil || absInt(st.Volume.Level-last) > 2 {
			if s.Log != nil {
				s.Log.Info("fade stopped", "timer", t.ID, "device", t.DeviceID)
			}

			return
		}

		frac := float64(s.now().Sub(begin)) / float64(dur)
		if frac > 1 {
			frac = 1
		}

		level := from + int(float64(to-from)*frac)
		if level != last {
			if err := c.SetVolume(level); err != nil {
				return
			}

			last = level
		}

		if frac >= 1 {
			return
		}
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}

	return v
}
