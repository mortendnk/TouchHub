// Package safety holds the volume rules every part of TouchHub obeys: a hard
// maximum, a limit on how far one command may raise the volume, and quiet
// hours with a lower maximum at night.
package safety

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mortendnk/touchhub/server/internal/store"
)

// QuietHours lowers the maximum volume during a daily time window.
type QuietHours struct {
	Enabled   bool   `json:"enabled"`
	Start     string `json:"start"`      // "22:00", local time
	End       string `json:"end"`        // "07:00", may be before Start (over midnight)
	MaxVolume int    `json:"max_volume"` // 0..100
	// Enforce also turns down changes made on the speaker itself (buttons,
	// remote, other apps) while the window is active.
	Enforce bool `json:"enforce"`
}

// DefaultQuietHours is what a new installation starts with.
var DefaultQuietHours = QuietHours{Enabled: true, Start: "22:00", End: "07:00", MaxVolume: 20}

const settingKey = "quiet_hours"

// Guard applies the rules. The zero value allows everything.
type Guard struct {
	Store    *store.Store
	Location *time.Location
	// MaxVolume caps every volume (0 means 100).
	MaxVolume int
	// MaxVolumeStep limits how far one command may raise the volume (0 = no limit).
	MaxVolumeStep int
	Log           *slog.Logger
	// Now is for tests.
	Now func() time.Time

	mu     sync.Mutex
	quiet  *QuietHours
	loaded bool
}

func (g *Guard) now() time.Time {
	t := time.Now()
	if g != nil && g.Now != nil {
		t = g.Now()
	}

	if g != nil && g.Location != nil {
		t = t.In(g.Location)
	}

	return t
}

// QuietHours returns the stored setting (or the default).
func (g *Guard) QuietHours(ctx context.Context) QuietHours {
	if g == nil {
		return QuietHours{}
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	if g.loaded && g.quiet != nil {
		return *g.quiet
	}

	q := DefaultQuietHours

	if g.Store != nil {
		if raw, err := g.Store.GetSetting(ctx, settingKey); err == nil && raw != "" {
			var stored QuietHours
			if json.Unmarshal([]byte(raw), &stored) == nil {
				q = stored
			}
		}
	}

	g.quiet, g.loaded = &q, true

	return q
}

// SetQuietHours validates and stores q.
func (g *Guard) SetQuietHours(ctx context.Context, q QuietHours) error {
	if err := q.Validate(); err != nil {
		return err
	}

	raw, _ := json.Marshal(q)
	if g.Store != nil {
		if err := g.Store.SetSetting(ctx, settingKey, string(raw)); err != nil {
			return err
		}
	}

	g.mu.Lock()
	g.quiet, g.loaded = &q, true
	g.mu.Unlock()

	return nil
}

// ErrInvalid marks a bad quiet hours setting.
var ErrInvalid = errors.New("invalid quiet hours")

// Validate checks times and volume.
func (q QuietHours) Validate() error {
	if _, err := parseClock(q.Start); err != nil {
		return fmt.Errorf("%w: start: %w", ErrInvalid, err)
	}

	if _, err := parseClock(q.End); err != nil {
		return fmt.Errorf("%w: end: %w", ErrInvalid, err)
	}

	if q.MaxVolume < 0 || q.MaxVolume > 100 {
		return fmt.Errorf("%w: max_volume must be 0 to 100", ErrInvalid)
	}

	return nil
}

func parseClock(s string) (int, error) {
	h, m, ok := strings.Cut(strings.TrimSpace(s), ":")
	if !ok {
		return 0, fmt.Errorf("%q is not HH:MM", s)
	}

	hh, err1 := strconv.Atoi(h)
	mm, err2 := strconv.Atoi(m)

	if err1 != nil || err2 != nil || hh < 0 || hh > 23 || mm < 0 || mm > 59 {
		return 0, fmt.Errorf("%q is not HH:MM", s)
	}

	return hh*60 + mm, nil
}

// Active reports whether t falls into the window.
func (q QuietHours) Active(t time.Time) bool {
	if !q.Enabled {
		return false
	}

	start, err1 := parseClock(q.Start)
	end, err2 := parseClock(q.End)

	if err1 != nil || err2 != nil || start == end {
		return false
	}

	now := t.Hour()*60 + t.Minute()
	if start < end {
		return now >= start && now < end
	}

	return now >= start || now < end
}

// Max is the highest volume allowed right now and whether quiet hours set it.
func (g *Guard) Max(ctx context.Context) (int, bool) {
	maxVol := 100
	if g == nil {
		return maxVol, false
	}

	if g.MaxVolume > 0 && g.MaxVolume < 100 {
		maxVol = g.MaxVolume
	}

	if q := g.QuietHours(ctx); q.Active(g.now()) && q.MaxVolume < maxVol {
		return q.MaxVolume, true
	}

	return maxVol, false
}

// Limit returns the volume to set when want is requested on a device that
// is at current (nil if unknown). It applies the maximum, quiet hours and the
// step limit, and logs whenever it lowered the request.
func (g *Guard) Limit(ctx context.Context, device string, current *int, want int) int {
	maxVol, quiet := g.Max(ctx)
	v := max(0, min(maxVol, want))

	if g != nil && g.MaxVolumeStep > 0 && current != nil && v > *current+g.MaxVolumeStep {
		v = *current + g.MaxVolumeStep
	}

	if v != want && g != nil && g.Log != nil {
		g.Log.Warn("volume limited", "device", device, "requested", want, "set", v, "quiet_hours", quiet)
	}

	return v
}

// Enforced returns the maximum to push back to a speaker that was turned up
// on the device itself, or ok=false when nothing is to be done.
func (g *Guard) Enforced(ctx context.Context, level int) (int, bool) {
	if g == nil {
		return 0, false
	}

	q := g.QuietHours(ctx)
	if !q.Enforce || !q.Active(g.now()) || level <= q.MaxVolume {
		return 0, false
	}

	return q.MaxVolume, true
}
