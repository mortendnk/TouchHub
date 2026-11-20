package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/mortendnk/touchhub/server/internal/devices"
	"github.com/mortendnk/touchhub/server/internal/media"
	"github.com/mortendnk/touchhub/server/internal/store"
)

// Keys accepted by POST /devices/{id}/key.
var allowedKeys = []string{
	"PLAY", "PAUSE", "PLAY_PAUSE", "STOP", "PREV_TRACK", "NEXT_TRACK", "THUMBS_UP", "THUMBS_DOWN", "BOOKMARK",
	"POWER", "MUTE", "VOLUME_UP", "VOLUME_DOWN", "PRESET_1", "PRESET_2", "PRESET_3", "PRESET_4", "PRESET_5", "PRESET_6",
	"AUX_INPUT", "SHUFFLE_OFF", "SHUFFLE_ON", "REPEAT_OFF", "REPEAT_ONE", "REPEAT_ALL",
}

// toggleKey turns PLAY_PAUSE into PLAY or PAUSE: the client library (and
// the key list of the firmware) has no combined key.
func toggleKey(key string, st devices.State) string {
	if key != "PLAY_PAUSE" {
		return key
	}

	if np := st.NowPlaying; np != nil && (np.Status == "PLAY_STATE" || np.Status == "BUFFERING_STATE") {
		return "PAUSE"
	}

	return "PLAY"
}

func (s *Server) listDevices(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.Devices.List())
}

func (s *Server) addDevice(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Host string `json:"host"`
	}
	if !decodeBody(w, r, &req) {
		return
	}

	st, err := s.Devices.Add(r.Context(), strings.TrimSpace(req.Host))
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}

	writeJSON(w, http.StatusOK, st)
}

func (s *Server) discoverDevices(w http.ResponseWriter, r *http.Request) {
	found := s.Devices.DiscoverNow(r.Context())
	if found == nil {
		found = []devices.Found{}
	}

	writeJSON(w, http.StatusOK, found)
}

func (s *Server) getDevice(w http.ResponseWriter, r *http.Request) {
	st, err := s.Devices.Get(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, err)
		return
	}

	writeJSON(w, http.StatusOK, st)
}

func (s *Server) deleteDevice(w http.ResponseWriter, r *http.Request) {
	if err := s.Devices.Remove(r.Context(), chi.URLParam(r, "id")); err != nil {
		writeErr(w, err)
		return
	}

	ok(w)
}

func (s *Server) refreshDevice(w http.ResponseWriter, r *http.Request) {
	st, err := s.Devices.RefreshNow(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, err)
		return
	}

	writeJSON(w, http.StatusOK, st)
}

// control runs fn against the device and answers with the fresh state.
func (s *Server) control(w http.ResponseWriter, r *http.Request, fn func(ctx context.Context, id string, st devices.State) error) {
	id := chi.URLParam(r, "id")

	st, err := s.Devices.Get(id)
	if err != nil {
		writeErr(w, err)
		return
	}

	s.Devices.Touch(id)
	s.logger().Info("control", "device", id, "name", st.Name, "action", strings.TrimPrefix(r.URL.Path, "/api/v1/devices/"+id),
		"remote", clientAddr(r), "agent", r.UserAgent())

	if err := fn(r.Context(), id, st); err != nil {
		writeErr(w, err)
		return
	}

	st, err = s.Devices.RefreshNow(r.Context(), id)
	if err != nil {
		writeErr(w, err)
		return
	}

	writeJSON(w, http.StatusOK, st)
}

// VolumeRequest sets volume and/or mute. Level wins over Delta.
type VolumeRequest struct {
	Level *int  `json:"level,omitempty"` // 0..100
	Delta *int  `json:"delta,omitempty"` // relative change
	Mute  *bool `json:"mute,omitempty"`
}

func (s *Server) setVolume(w http.ResponseWriter, r *http.Request) {
	var req VolumeRequest
	if !decodeBody(w, r, &req) {
		return
	}

	s.control(w, r, func(_ context.Context, id string, st devices.State) error {
		c, err := s.Devices.Client(id)
		if err != nil {
			return err
		}

		switch {
		case req.Level != nil:
			if err := c.SetVolume(s.safeVolume(r.Context(), st, *req.Level)); err != nil {
				return err
			}
		case req.Delta != nil && st.Volume != nil:
			if err := c.SetVolume(s.safeVolume(r.Context(), st, st.Volume.Level+*req.Delta)); err != nil {
				return err
			}
		}

		if req.Mute != nil && st.Volume != nil && *req.Mute != st.Volume.Muted {
			return c.SendKey("MUTE")
		}

		return nil
	})
}

func (s *Server) setBass(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Level int `json:"level"`
	}
	if !decodeBody(w, r, &req) {
		return
	}

	s.control(w, r, func(_ context.Context, id string, st devices.State) error {
		if st.Bass == nil || !st.Bass.Available {
			return fmt.Errorf("%w: device has no bass control", errBadRequest)
		}

		c, err := s.Devices.Client(id)
		if err != nil {
			return err
		}

		return c.SetBass(clamp(req.Level, st.Bass.Min, st.Bass.Max))
	})
}

func (s *Server) sendKey(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Key string `json:"key"`
	}
	if !decodeBody(w, r, &req) {
		return
	}

	key := strings.ToUpper(strings.TrimSpace(req.Key))
	if !slices.Contains(allowedKeys, key) {
		writeError(w, http.StatusBadRequest, fmt.Errorf("unknown key %q", req.Key))
		return
	}

	s.control(w, r, func(ctx context.Context, id string, st devices.State) error {
		key := toggleKey(key, st)

		if handled, err := s.queueKey(ctx, id, key); handled {
			return err
		}

		c, err := s.Devices.Client(id)
		if err != nil {
			return err
		}

		return c.SendKey(key)
	})
}

func (s *Server) setPower(w http.ResponseWriter, r *http.Request) {
	var req struct {
		On bool `json:"on"`
	}
	if !decodeBody(w, r, &req) {
		return
	}

	s.control(w, r, func(_ context.Context, id string, st devices.State) error {
		standby := st.NowPlaying == nil || st.NowPlaying.Standby
		if req.On != standby {
			return nil // already in the wanted state; POWER is a toggle
		}

		c, err := s.Devices.Client(id)
		if err != nil {
			return err
		}

		return c.SendKey("POWER")
	})
}

func (s *Server) selectSource(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Source        string `json:"source"`
		SourceAccount string `json:"source_account"`
	}
	if !decodeBody(w, r, &req) {
		return
	}

	s.control(w, r, func(_ context.Context, id string, st devices.State) error {
		known := false

		for _, src := range st.Sources {
			if src.Source == req.Source && (req.SourceAccount == "" || src.Account == req.SourceAccount) {
				known = true

				if req.SourceAccount == "" {
					req.SourceAccount = src.Account
				}

				break
			}
		}

		if !known {
			return fmt.Errorf("%w: source %q not offered by this device", errBadRequest, req.Source)
		}

		c, err := s.Devices.Client(id)
		if err != nil {
			return err
		}

		return c.SelectSource(req.Source, req.SourceAccount)
	})
}

func (s *Server) setName(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if !decodeBody(w, r, &req) {
		return
	}

	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > 64 {
		writeError(w, http.StatusBadRequest, errors.New("name must have 1 to 64 characters"))
		return
	}

	s.control(w, r, func(ctx context.Context, id string, _ devices.State) error {
		c, err := s.Devices.Client(id)
		if err != nil {
			return err
		}

		if err := c.SetName(name); err != nil {
			return err
		}

		s.Devices.SetName(id, name)

		if d, err := s.Store.GetDevice(ctx, id); err == nil {
			d.Name = name
			_ = s.Store.UpsertDevice(ctx, d)
		}

		return nil
	})
}

// PlayRequest plays a stored station.
type PlayRequest struct {
	StationID string `json:"station_id"`
}

func (s *Server) playStation(w http.ResponseWriter, r *http.Request) {
	var req PlayRequest
	if !decodeBody(w, r, &req) {
		return
	}

	st, err := s.Store.GetStation(r.Context(), req.StationID)
	if err != nil {
		writeErr(w, err)
		return
	}

	s.control(w, r, func(_ context.Context, id string, d devices.State) error {
		c, err := s.Devices.Client(id)
		if err != nil {
			return err
		}

		if hasInternetRadio(d) {
			return c.SelectContentItem(media.StationContentItem(s.PublicURL, st))
		}

		// Speakers that are not on TouchHub yet have no internet radio
		// source (the cloud hands it out). UPnP playback of the stream
		// proxy URL works without any cloud.
		return c.PlayURLViaUPnP(media.StreamURL(s.PublicURL, st.ID))
	})
}

// hasInternetRadio reports whether the device offers LOCAL_INTERNET_RADIO.
// An unknown source list (not read yet) counts as yes.
func hasInternetRadio(d devices.State) bool {
	if len(d.Sources) == 0 {
		return true
	}

	for _, src := range d.Sources {
		if src.Source == "LOCAL_INTERNET_RADIO" {
			return true
		}
	}

	return false
}

var errNoRadioSource = fmt.Errorf("%w: this speaker offers no internet radio source yet; migrate it to TouchHub first (playing directly works meanwhile)", errBadRequest)

func (s *Server) listPresets(w http.ResponseWriter, r *http.Request) {
	st, err := s.Devices.Get(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, err)
		return
	}

	writeJSON(w, http.StatusOK, st.Presets)
}

func slotParam(r *http.Request) (int, error) {
	slot, err := strconv.Atoi(chi.URLParam(r, "slot"))
	if err != nil || slot < 1 || slot > 6 {
		return 0, fmt.Errorf("%w: slot must be 1 to 6", errBadRequest)
	}

	return slot, nil
}

// PresetRequest fills a hardware preset slot with a stored station, or with
// whatever the device is playing right now.
type PresetRequest struct {
	StationID      string `json:"station_id,omitempty"`
	FromNowPlaying bool   `json:"from_now_playing,omitempty"`
}

func (s *Server) storePreset(w http.ResponseWriter, r *http.Request) {
	slot, err := slotParam(r)
	if err != nil {
		writeErr(w, err)
		return
	}

	var req PresetRequest
	if !decodeBody(w, r, &req) {
		return
	}

	var station store.Station

	if !req.FromNowPlaying {
		if station, err = s.Store.GetStation(r.Context(), req.StationID); err != nil {
			writeErr(w, err)
			return
		}
	}

	s.control(w, r, func(_ context.Context, id string, d devices.State) error {
		c, err := s.Devices.Client(id)
		if err != nil {
			return err
		}

		if !req.FromNowPlaying && !hasInternetRadio(d) {
			return errNoRadioSource
		}

		if req.FromNowPlaying {
			return c.StoreCurrentAsPreset(slot)
		}

		return c.StorePreset(slot, media.StationContentItem(s.PublicURL, station))
	})
}

func (s *Server) removePreset(w http.ResponseWriter, r *http.Request) {
	slot, err := slotParam(r)
	if err != nil {
		writeErr(w, err)
		return
	}

	s.control(w, r, func(_ context.Context, id string, _ devices.State) error {
		c, err := s.Devices.Client(id)
		if err != nil {
			return err
		}

		return c.RemovePreset(slot)
	})
}

func (s *Server) playPreset(w http.ResponseWriter, r *http.Request) {
	slot, err := slotParam(r)
	if err != nil {
		writeErr(w, err)
		return
	}

	s.control(w, r, func(_ context.Context, id string, _ devices.State) error {
		c, err := s.Devices.Client(id)
		if err != nil {
			return err
		}

		if err := c.SelectPreset(slot); err != nil {
			return err
		}

		// Give the speaker a moment so the answer already shows the station.
		time.Sleep(300 * time.Millisecond)

		return nil
	})
}

func clamp(v, lo, hi int) int {
	if lo == 0 && hi == 0 {
		return v // range unknown
	}

	return max(lo, min(hi, v))
}

// safeVolume caps a requested volume: never above MaxVolume, and never more
// than MaxVolumeStep above the current level in one request, so a stray tap
// or a buggy client cannot blast a speaker at night.
func (s *Server) safeVolume(ctx context.Context, st devices.State, want int) int {
	var cur *int
	if st.Volume != nil {
		cur = &st.Volume.Level
	}

	return s.Safety.Limit(ctx, st.DeviceID, cur, want)
}

func clientAddr(r *http.Request) string {
	if f := r.Header.Get("X-Forwarded-For"); f != "" {
		return f + " via " + r.RemoteAddr
	}

	return r.RemoteAddr
}
