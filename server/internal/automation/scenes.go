// Package automation runs scenes (and later timers and webhooks).
package automation

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/mortendnk/touchhub/server/internal/devices"
	"github.com/mortendnk/touchhub/server/internal/media"
	"github.com/mortendnk/touchhub/server/internal/safety"
	"github.com/mortendnk/touchhub/server/internal/store"
)

// Step is the outcome of one scene action.
type Step struct {
	DeviceID string `json:"device_id"`
	Name     string `json:"name"`
	OK       bool   `json:"ok"`
	Detail   string `json:"detail,omitempty"`
}

// Runner executes scenes against the device manager.
type Runner struct {
	Devices   *devices.Manager
	Store     *store.Store
	PublicURL string
	// Safety caps scene and alarm volumes (maximum and quiet hours).
	Safety *safety.Guard
	Log    *slog.Logger
	// WakeDelay is the pause after switching a speaker on before the next
	// command, default 1.5s.
	WakeDelay time.Duration
}

// Run executes all actions of a scene. Devices are handled one after the
// other; a failing action does not stop the rest.
func (r *Runner) Run(ctx context.Context, sc store.Scene) []Step {
	out := make([]Step, 0, len(sc.Actions))

	for _, a := range sc.Actions {
		st, err := r.Devices.Get(a.DeviceID)
		step := Step{DeviceID: a.DeviceID, Name: st.Name}

		if err == nil {
			err = r.apply(ctx, a, st)
		}

		if err != nil {
			step.Detail = err.Error()
		} else {
			step.OK = true
		}

		if r.Log != nil {
			r.Log.Info("scene step", "scene", sc.Name, "device", a.DeviceID, "ok", step.OK, "detail", step.Detail)
		}

		out = append(out, step)

		_, _ = r.Devices.RefreshNow(ctx, a.DeviceID)
	}

	return out
}

func (r *Runner) apply(ctx context.Context, a store.SceneAction, st devices.State) error {
	if !st.Online {
		return errors.New("device offline")
	}

	c, err := r.Devices.Client(a.DeviceID)
	if err != nil {
		return err
	}

	standby := st.NowPlaying == nil || st.NowPlaying.Standby

	if a.Power != nil && !*a.Power {
		if standby {
			return nil
		}

		return c.SendKey("POWER")
	}

	wake := func() error {
		if !standby {
			return nil
		}

		if err := c.SendKey("POWER"); err != nil {
			return err
		}

		standby = false

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(r.wakeDelay()):
		}

		return nil
	}

	r.Devices.Touch(a.DeviceID)

	// Volume first, so content never starts loud.
	if a.Volume != nil {
		if err := c.SetVolume(r.Safety.Limit(ctx, a.DeviceID, nil, *a.Volume)); err != nil {
			return fmt.Errorf("volume: %w", err)
		}
	}

	switch {
	case a.StationID != "":
		station, err := r.Store.GetStation(ctx, a.StationID)
		if err != nil {
			return fmt.Errorf("station %s: %w", a.StationID, err)
		}

		if err := c.SelectContentItem(media.StationContentItem(r.PublicURL, station)); err != nil {
			return fmt.Errorf("play station: %w", err)
		}
	case a.Preset >= 1 && a.Preset <= 6:
		if err := c.SelectPreset(a.Preset); err != nil {
			return fmt.Errorf("preset %d: %w", a.Preset, err)
		}
	case a.Source != "":
		account := a.SourceAccount
		if account == "" {
			for _, s := range st.Sources {
				if s.Source == a.Source {
					account = s.Account
					break
				}
			}
		}

		if err := c.SelectSource(a.Source, account); err != nil {
			return fmt.Errorf("source %s: %w", a.Source, err)
		}
	case a.Power != nil && *a.Power:
		if err := wake(); err != nil {
			return err
		}
	}

	if a.AudioMode != "" {
		ep, err := r.Devices.Endpoint(a.DeviceID)
		if err != nil {
			return err
		}

		delay := 0
		if st.Pro != nil && st.Pro.AVSyncDelay != nil {
			delay = *st.Pro.AVSyncDelay
		}

		body := fmt.Sprintf(`<audiodspcontrols audiomode="%s" videosyncaudiodelay="%d" />`, a.AudioMode, delay)
		if err := devices.PostXML(ctx, ep, "/audiodspcontrols", body, 5*time.Second); err != nil {
			return fmt.Errorf("audio mode: %w", err)
		}
	}

	return nil
}

func (r *Runner) wakeDelay() time.Duration {
	if r.WakeDelay == 0 {
		return 1500 * time.Millisecond
	}

	return r.WakeDelay
}

// TVModeScene builds the "TV-Modus" scene: every device with a TV input
// switches to TV with dialog mode, all other speakers go to standby.
func TVModeScene(name string, list []devices.State) (store.Scene, error) {
	sc := store.Scene{Name: name}
	on, off := true, false
	tv := 0

	for _, d := range list {
		if d.Profile.Has(devices.FeatureTV) {
			a := store.SceneAction{DeviceID: d.DeviceID, Power: &on, Source: "PRODUCT", SourceAccount: "TV"}
			if d.Pro != nil && containsMode(d.Pro.AudioModes, "AUDIO_MODE_DIALOG") {
				a.AudioMode = "AUDIO_MODE_DIALOG"
			}

			sc.Actions = append(sc.Actions, a)
			tv++

			continue
		}

		sc.Actions = append(sc.Actions, store.SceneAction{DeviceID: d.DeviceID, Power: &off})
	}

	if tv == 0 {
		return sc, errors.New("no speaker with a TV input known")
	}

	return sc, nil
}

func containsMode(list []string, m string) bool {
	for _, x := range list {
		if x == m {
			return true
		}
	}

	return false
}
