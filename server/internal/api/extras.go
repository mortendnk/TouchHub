package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gesellix/bose-soundtouch/pkg/models"
	"github.com/go-chi/chi/v5"

	"github.com/mortendnk/touchhub/server/internal/automation"
	"github.com/mortendnk/touchhub/server/internal/devices"
	"github.com/mortendnk/touchhub/server/internal/events"
	"github.com/mortendnk/touchhub/server/internal/media"
	"github.com/mortendnk/touchhub/server/internal/store"
)

// Features of the former Bose app that are not soundbar specific: speaker
// settings, Bluetooth, recently played, announcements, play everywhere and
// copying presets, plus quiet hours.

// ---- speaker settings ----

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	st, err := s.Devices.Get(id)
	if err != nil {
		writeErr(w, err)
		return
	}

	ep, err := s.Devices.Endpoint(id)
	if err != nil {
		writeErr(w, err)
		return
	}

	c, err := s.Devices.Client(id)
	if err != nil {
		writeErr(w, err)
		return
	}

	set := devices.ReadSettings(r.Context(), ep, c, st, s.timeout())
	set.StartVolume = s.StartVolume(r.Context(), id)

	writeJSON(w, http.StatusOK, set)
}

// StartVolume is the stored start volume of a speaker (0 = off).
func (s *Server) StartVolume(ctx context.Context, id string) int {
	v, err := s.Store.GetSetting(ctx, "start_volume."+id)
	if err != nil {
		return 0
	}

	n, _ := strconv.Atoi(v)

	return n
}

// SettingsRequest changes speaker settings; omitted fields stay as they are.
type SettingsRequest struct {
	ClockEnabled    *bool   `json:"clock_enabled,omitempty"`
	ClockFormat     string  `json:"clock_format,omitempty"` // "12", "24", "auto"
	ClockBrightness *int    `json:"clock_brightness,omitempty"`
	SyncClock       bool    `json:"sync_clock,omitempty"` // set the speaker clock to the server time
	AutoOff         *bool   `json:"auto_off,omitempty"`
	AuxName         *string `json:"aux_name,omitempty"`
	StartVolume     *int    `json:"start_volume,omitempty"` // 0 switches it off
}

var errSettingNotTaken = errors.New("the speaker did not take the setting")

func (s *Server) patchSettings(w http.ResponseWriter, r *http.Request) {
	var req SettingsRequest
	if !decodeBody(w, r, &req) {
		return
	}

	clock := req.ClockEnabled != nil || req.ClockFormat != "" || req.ClockBrightness != nil || req.SyncClock
	if !clock && req.AutoOff == nil && req.AuxName == nil && req.StartVolume == nil {
		writeError(w, http.StatusBadRequest, errNothingToChange)
		return
	}

	id := chi.URLParam(r, "id")

	st, err := s.Devices.Get(id)
	if err != nil {
		writeErr(w, err)
		return
	}

	s.logger().Info("control", "device", id, "name", st.Name, "action", "settings", "remote", clientAddr(r), "agent", r.UserAgent())

	if req.StartVolume != nil {
		if *req.StartVolume < 0 || *req.StartVolume > 100 {
			writeError(w, http.StatusBadRequest, errors.New("start_volume must be 0 (off) to 100"))
			return
		}

		if err := s.Store.SetSetting(r.Context(), "start_volume."+id, strconv.Itoa(*req.StartVolume)); err != nil {
			writeErr(w, err)
			return
		}
	}

	if err := s.applySettings(st, req); err != nil {
		writeErr(w, err)
		return
	}

	s.Devices.Reinspect(id)

	st, err = s.Devices.RefreshNow(r.Context(), id)
	if err != nil {
		writeErr(w, err)
		return
	}

	ep, _ := s.Devices.Endpoint(id)
	c, _ := s.Devices.Client(id)
	got := devices.ReadSettings(r.Context(), ep, c, st, s.timeout())

	got.StartVolume = s.StartVolume(r.Context(), id)

	if err := settingsTaken(req, got); err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}

	writeJSON(w, http.StatusOK, got)
}

func (s *Server) applySettings(st devices.State, req SettingsRequest) error {
	c, err := s.Devices.Client(st.DeviceID)
	if err != nil {
		return err
	}

	clockChange := req.ClockEnabled != nil || req.ClockFormat != "" || req.ClockBrightness != nil
	if (clockChange || req.SyncClock) && !st.Profile.Has(devices.FeatureClock) {
		return fmt.Errorf("%w: this speaker has no clock display", errBadRequest)
	}

	if clockChange {
		cr := models.NewClockDisplayRequest()
		if req.ClockEnabled != nil {
			cr.SetEnabled(*req.ClockEnabled)
		}

		if req.ClockFormat != "" {
			if !slices.Contains([]string{"12", "24", "auto"}, req.ClockFormat) {
				return fmt.Errorf("%w: clock_format must be 12, 24 or auto", errBadRequest)
			}

			cr.SetFormat(models.ClockFormat(req.ClockFormat))
		}

		if req.ClockBrightness != nil {
			if *req.ClockBrightness < 0 || *req.ClockBrightness > 100 {
				return fmt.Errorf("%w: clock_brightness must be 0 to 100", errBadRequest)
			}

			cr.SetBrightness(*req.ClockBrightness)
		}

		if err := c.SetClockDisplay(cr); err != nil {
			return err
		}
	}

	if req.SyncClock {
		if err := c.SetClockTimeNow(); err != nil {
			return err
		}
	}

	if req.AutoOff != nil {
		if err := c.SetSystemTimeout(&models.SystemTimeout{PowerSavingEnabled: *req.AutoOff}); err != nil {
			return err
		}
	}

	if req.AuxName != nil {
		name := strings.TrimSpace(*req.AuxName)
		if name == "" || len(name) > 32 {
			return fmt.Errorf("%w: aux_name must have 1 to 32 characters", errBadRequest)
		}

		if !st.Profile.Has(devices.FeatureAUX) {
			return fmt.Errorf("%w: this speaker has no AUX input", errBadRequest)
		}

		if err := c.RenameSource("AUX", "AUX", name); err != nil {
			return err
		}
	}

	return nil
}

func settingsTaken(req SettingsRequest, got devices.Settings) error {
	switch {
	case req.ClockEnabled != nil && (got.Clock == nil || got.Clock.Enabled != *req.ClockEnabled),
		req.ClockFormat != "" && (got.Clock == nil || got.Clock.Format != req.ClockFormat),
		req.ClockBrightness != nil && (got.Clock == nil || absDiff(got.Clock.Brightness, *req.ClockBrightness) > 5):
		return fmt.Errorf("%w: clock display", errSettingNotTaken)
	case req.AutoOff != nil && (got.AutoOff == nil || *got.AutoOff != *req.AutoOff):
		return fmt.Errorf("%w: auto-off", errSettingNotTaken)
	case req.AuxName != nil && (got.AuxName == nil || *got.AuxName != strings.TrimSpace(*req.AuxName)):
		return fmt.Errorf("%w: AUX name", errSettingNotTaken)
	}

	return nil
}

func absDiff(a, b int) int {
	if a > b {
		return a - b
	}

	return b - a
}

// ---- Bluetooth ----

// BluetoothRequest: action "pair" (make the speaker visible for a new
// phone), "select" (switch to Bluetooth) or "clear" (forget all phones).
type BluetoothRequest struct {
	Action string `json:"action"`
}

func (s *Server) bluetooth(w http.ResponseWriter, r *http.Request) {
	var req BluetoothRequest
	if !decodeBody(w, r, &req) {
		return
	}

	if req.Action == "clear" && roleOf(r) != roleAdmin {
		writeError(w, http.StatusForbidden, errAdminOnly)
		return
	}

	s.control(w, r, func(_ context.Context, id string, st devices.State) error {
		if !st.Profile.Has(devices.FeatureBluetooth) {
			return fmt.Errorf("%w: this speaker has no Bluetooth", errBadRequest)
		}

		c, err := s.Devices.Client(id)
		if err != nil {
			return err
		}

		switch req.Action {
		case "pair":
			err = c.EnterBluetoothPairing()
		case "select":
			err = c.SelectBluetooth()
		case "clear":
			err = c.ClearBluetoothPaired()
		default:
			return fmt.Errorf("%w: action must be pair, select or clear", errBadRequest)
		}

		if err == nil {
			s.Devices.Reinspect(id)
			time.Sleep(300 * time.Millisecond) // let now playing follow
		}

		return err
	})
}

// ---- recently played ----

// RecentItem is one entry of the speaker's history.
type RecentItem struct {
	Index         int       `json:"index"`
	Name          string    `json:"name"`
	Source        string    `json:"source"`
	SourceAccount string    `json:"source_account,omitempty"`
	PlayedAt      time.Time `json:"played_at"`
	// Playable is false for services that ended with the Bose cloud
	// (TuneIn via Bose, SiriusXM, ...) or need an account TouchHub has not.
	Playable  bool   `json:"playable"`
	StationID string `json:"station_id,omitempty"`
	StreamURL string `json:"stream_url,omitempty"`
}

func (s *Server) readRecents(id string) ([]RecentItem, []models.RecentsResponseItem, error) {
	c, err := s.Devices.Client(id)
	if err != nil {
		return nil, nil, err
	}

	rr, err := c.GetRecents()
	if err != nil {
		return nil, nil, err
	}

	out := make([]RecentItem, 0, len(rr.Items))
	seen := map[string]bool{}

	for i, it := range rr.Items {
		ci := it.ContentItem
		if ci == nil {
			continue
		}

		item := RecentItem{Index: i, Name: ci.ItemName, Source: ci.Source, SourceAccount: ci.SourceAccount, PlayedAt: time.Unix(it.UTCTime, 0).UTC()}

		switch ci.Source {
		case "LOCAL_INTERNET_RADIO":
			if rs, ok := media.ResolveForeignStation(ci.Location); ok {
				item.Playable, item.StreamURL = true, rs.StreamURL
				item.StationID, _ = media.StationIDFromStream(rs.StreamURL)

				if rs.Name != "" {
					item.Name = rs.Name
				}
			}
		case "TUNEIN":
			if sid, ok := media.TuneInStationID(ci.Location); ok && s.TuneIn != nil {
				item.Playable, item.StreamURL = true, "tunein:"+sid
			}
		case "AUX", "BLUETOOTH", "PRODUCT":
			item.Playable = true
			if item.Name == "" || item.Name == ci.Source {
				item.Name = ci.SourceAccount
			}
		}

		// The same station often appears many times; keep the newest.
		key := ci.Source + "|" + strings.ToLower(item.Name)
		if seen[key] {
			continue
		}

		seen[key] = true
		out = append(out, item)
	}

	return out, rr.Items, nil
}

func (s *Server) listRecents(w http.ResponseWriter, r *http.Request) {
	items, _, err := s.readRecents(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, err)
		return
	}

	writeJSON(w, http.StatusOK, items)
}

func (s *Server) playRecent(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Index int `json:"index"`
	}
	if !decodeBody(w, r, &req) {
		return
	}

	s.control(w, r, func(ctx context.Context, id string, d devices.State) error {
		items, _, err := s.readRecents(id)
		if err != nil {
			return err
		}

		idx := slices.IndexFunc(items, func(it RecentItem) bool { return it.Index == req.Index })
		if idx < 0 {
			return fmt.Errorf("%w: no recent item %d", errBadRequest, req.Index)
		}

		it := items[idx]
		if !it.Playable {
			return fmt.Errorf("%w: %s can no longer be played without the Bose cloud", errBadRequest, it.Name)
		}

		c, err := s.Devices.Client(id)
		if err != nil {
			return err
		}

		var st store.Station

		switch it.Source {
		case "LOCAL_INTERNET_RADIO":
			st, err = s.stationFor(ctx, it)
		case "TUNEIN":
			st, err = s.tuneInStation(ctx, strings.TrimPrefix(it.StreamURL, "tunein:"), it.Name)
		default:
			return c.SelectSource(it.Source, it.SourceAccount)
		}

		if err != nil {
			return err
		}

		if hasInternetRadio(d) {
			return c.SelectContentItem(media.StationContentItem(s.PublicURL, st))
		}

		return c.PlayURLViaUPnP(media.StreamURL(s.PublicURL, st.ID))
	})
}

// stationFor returns the TouchHub station behind a recent item. Stations of
// other servers become TouchHub stations, so the speaker never talks to that
// server again.
func (s *Server) stationFor(ctx context.Context, it RecentItem) (store.Station, error) {
	if it.StationID != "" {
		if st, err := s.Store.GetStation(ctx, it.StationID); err == nil {
			return st, nil
		}
	}

	if it.StreamURL == "" || it.StationID != "" {
		return store.Station{}, fmt.Errorf("%w: station of %q is unknown", errBadRequest, it.Name)
	}

	return s.Store.UpsertStation(ctx, store.Station{Name: it.Name, StreamURL: it.StreamURL, Source: "recent"})
}

// ---- announcements ----

// NotifyRequest plays a short sound over the current content; the speaker
// returns to what it played before. Without URL the built-in gong plays.
type NotifyRequest struct {
	URL     string `json:"url,omitempty"`
	Volume  *int   `json:"volume,omitempty"`
	Message string `json:"message,omitempty"` // shown in the speaker's now playing
}

func (s *Server) notify(w http.ResponseWriter, r *http.Request) {
	var req NotifyRequest
	if !decodeBody(w, r, &req) {
		return
	}

	if req.URL != "" {
		u, err := url.Parse(req.URL)
		if err != nil || u.Scheme != "http" || u.Host == "" {
			writeError(w, http.StatusBadRequest, errors.New("url must be a plain http:// address (speakers cannot play https)"))
			return
		}
	}

	clip, mime, _ := s.clipURL(req.URL)

	s.control(w, r, func(_ context.Context, id string, _ devices.State) error {
		go s.announce(id, clip, mime, firstNonEmpty(req.Message, "TouchHub"), req.Volume)
		return nil
	})
}

// ---- play everywhere ----

func (s *Server) party(w http.ResponseWriter, r *http.Request) {
	s.control(w, r, func(ctx context.Context, id string, _ devices.State) error {
		g := store.Group{Name: "Überall", MasterID: id}

		for _, d := range s.Devices.List() {
			if d.Online && d.DeviceID != id {
				g.Members = append(g.Members, d.DeviceID)
			}
		}

		if len(g.Members) == 0 {
			return fmt.Errorf("%w: no other speaker is online", errBadRequest)
		}

		return s.Devices.ApplyGroup(ctx, g)
	})
}

// ---- copy presets ----

// CopyPresetsRequest copies all six presets to other speakers.
type CopyPresetsRequest struct {
	Targets []string `json:"targets"`
}

// CopyPresetsResult reports per target speaker.
type CopyPresetsResult struct {
	DeviceID string `json:"device_id"`
	Copied   int    `json:"copied"`
	Error    string `json:"error,omitempty"`
}

func (s *Server) copyPresets(w http.ResponseWriter, r *http.Request) {
	var req CopyPresetsRequest
	if !decodeBody(w, r, &req) {
		return
	}

	id := chi.URLParam(r, "id")
	if len(req.Targets) == 0 {
		writeError(w, http.StatusBadRequest, errors.New("targets must name at least one speaker"))
		return
	}

	c, err := s.Devices.Client(id)
	if err != nil {
		writeErr(w, err)
		return
	}

	presets, err := c.GetPresets()
	if err != nil {
		writeErr(w, err)
		return
	}

	s.logger().Info("control", "device", id, "action", "presets/copy", "targets", req.Targets, "remote", clientAddr(r))

	results := make([]CopyPresetsResult, 0, len(req.Targets))

	for _, target := range req.Targets {
		res := CopyPresetsResult{DeviceID: target}
		if err := s.copyPresetsTo(r.Context(), presets, id, target, &res); err != nil {
			res.Error = err.Error()
		}

		results = append(results, res)
		s.Devices.Refresh(target)
	}

	writeJSON(w, http.StatusOK, results)
}

func (s *Server) copyPresetsTo(ctx context.Context, presets *models.Presets, from, target string, res *CopyPresetsResult) error {
	if target == from {
		return errors.New("source and target are the same speaker")
	}

	st, err := s.Devices.Get(target)
	if err != nil {
		return err
	}

	tc, err := s.Devices.Client(target)
	if err != nil {
		return err
	}

	for _, p := range presets.Preset {
		if p.ContentItem == nil || p.ID < 1 || p.ID > 6 {
			continue
		}

		ci := p.ContentItem

		if ci.Source == "TUNEIN" && s.TuneIn != nil {
			station, err := s.tuneInStation(ctx, ci.Location, ci.ItemName)
			if err != nil {
				return fmt.Errorf("preset %d: %w", p.ID, err)
			}

			if !hasInternetRadio(st) {
				return errNoRadioSource
			}

			ci = media.StationContentItem(s.PublicURL, station)
		}

		if ci.Source == "LOCAL_INTERNET_RADIO" {
			if !hasInternetRadio(st) {
				return errNoRadioSource
			}

			// Re-point at TouchHub, whatever server the original used.
			if rs, ok := media.ResolveForeignStation(ci.Location); ok {
				sid, own := media.StationIDFromStream(rs.StreamURL)

				station, err := s.Store.GetStation(ctx, sid)
				if !own || err != nil {
					station, err = s.Store.UpsertStation(ctx, store.Station{Name: firstNonEmpty(rs.Name, ci.ItemName), StreamURL: rs.StreamURL, ImageURL: rs.ImageURL, Source: "preset"})
					if err != nil {
						return err
					}
				}

				ci = media.StationContentItem(s.PublicURL, station)
			}
		}

		if err := tc.StorePreset(p.ID, ci); err != nil {
			return fmt.Errorf("preset %d: %w", p.ID, err)
		}

		res.Copied++
	}

	return nil
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}

	return ""
}

// ---- quiet hours ----

func (s *Server) getQuietHours(w http.ResponseWriter, r *http.Request) {
	q := s.Safety.QuietHours(r.Context())
	maxVol, active := s.Safety.Max(r.Context())

	writeJSON(w, http.StatusOK, map[string]any{"quiet_hours": q, "active": active, "max_volume_now": maxVol})
}

func (s *Server) putQuietHours(w http.ResponseWriter, r *http.Request) {
	if s.Safety == nil {
		writeError(w, http.StatusServiceUnavailable, errors.New("volume safety is not configured"))
		return
	}

	// Fields left out keep their value (clients may omit defaults).
	q := s.Safety.QuietHours(r.Context())
	if !decodeBody(w, r, &q) {
		return
	}

	if err := s.Safety.SetQuietHours(r.Context(), q); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	s.logger().Info("quiet hours changed", "enabled", q.Enabled, "start", q.Start, "end", q.End, "max", q.MaxVolume, "enforce", q.Enforce, "remote", clientAddr(r))

	s.getQuietHours(w, r)
}

// ---- move playback to another speaker ----

// HandoffRequest moves what a speaker plays to another one.
type HandoffRequest struct {
	To string `json:"to"`
	// Keep leaves the first speaker playing (play on both, not a group).
	Keep bool `json:"keep,omitempty"`
}

func (s *Server) handoff(w http.ResponseWriter, r *http.Request) {
	var req HandoffRequest
	if !decodeBody(w, r, &req) {
		return
	}

	s.control(w, r, func(ctx context.Context, id string, from devices.State) error {
		return s.moveTo(ctx, id, from, req.To, req.Keep)
	})
}

// moveTo plays what speaker id plays on speaker toID, with the same
// loudness, and switches id off unless keep is set.
func (s *Server) moveTo(ctx context.Context, id string, from devices.State, toID string, keep bool) error {
	to, err := s.Devices.Get(toID)
	if err != nil {
		return err
	}

	if to.DeviceID == id {
		return fmt.Errorf("%w: choose another speaker", errBadRequest)
	}

	s.Devices.Touch(to.DeviceID)

	tc, err := s.Devices.Client(to.DeviceID)
	if err != nil {
		return err
	}

	fc, err := s.Devices.Client(id)
	if err != nil {
		return err
	}

	if err := s.movable(id, from); err != nil {
		return err
	}

	// The new speaker keeps its own volume, only capped by the safety rules
	// before and right after it starts.
	settled := s.capVolume(ctx, to)
	defer settled()

	if s.Player.Active(id) {
		if err := s.Player.Move(ctx, id, to.DeviceID); err != nil {
			return err
		}
	} else {
		np, err := fc.GetNowPlaying()
		if err != nil {
			return err
		}

		// Speakers without internet radio source play the stream proxy
		// over UPnP instead.
		rs, isStation := media.ResolveForeignStation(np.ContentItem.Location)

		switch {
		case np.Source == "LOCAL_INTERNET_RADIO" && isStation && !hasInternetRadio(to):
			if err := tc.PlayURLViaUPnP(rs.StreamURL); err != nil {
				return err
			}
		default:
			if err := tc.SelectContentItem(np.ContentItem); err != nil {
				return err
			}
		}
	}

	if !keep {
		if np, err := fc.GetNowPlaying(); err == nil && np.Source != "STANDBY" {
			_ = fc.SendKey("POWER")
		}
	}

	s.Devices.Refresh(to.DeviceID)

	return nil
}

// errNotMovable: the speaker plays an input (TV, AUX, Bluetooth) or a
// source without a location, which only it can send.
var errNotMovable = errors.New("cannot move")

// movable reports whether what speaker id plays can be played elsewhere.
func (s *Server) movable(id string, st devices.State) error {
	if s.Player.Active(id) {
		return nil
	}

	c, err := s.Devices.Client(id)
	if err != nil {
		return err
	}

	np, err := c.GetNowPlaying()
	if err != nil {
		return err
	}

	switch {
	case np.Source == "STANDBY":
		return fmt.Errorf("%w: %s plays nothing", errBadRequest, st.Name)
	case np.Source == "AUX" || np.Source == "BLUETOOTH" || np.Source == "PRODUCT":
		return fmt.Errorf("%w: %w: an input of %s cannot move to another speaker (play it on both instead)", errBadRequest, errNotMovable, st.Name)
	case np.ContentItem == nil || np.ContentItem.Location == "":
		return fmt.Errorf("%w: %w: this source cannot be moved", errBadRequest, errNotMovable)
	}

	return nil
}

// ---- choose the speakers that play ----

// SpeakersRequest names every speaker that should play what the speaker in
// the path plays. Speakers join as a multiroom zone; leaving out the speaker
// that leads moves the playback to the first one named.
type SpeakersRequest struct {
	DeviceIDs []string `json:"device_ids"`
}

// SpeakersResult names the speaker that now leads the playback and all
// speakers that play.
type SpeakersResult struct {
	Master    string   `json:"master"`
	DeviceIDs []string `json:"device_ids"`
}

// zoneOf returns the leading speaker of id's playback and its members.
func (s *Server) zoneOf(id string) (string, []string) {
	for _, d := range s.Devices.List() {
		if d.Zone == nil || d.Zone.Role != "master" {
			continue
		}

		var members []string

		in := d.DeviceID == id
		for _, m := range d.Zone.Members {
			if m.DeviceID == d.DeviceID {
				continue
			}

			members = append(members, m.DeviceID)
			in = in || m.DeviceID == id
		}

		if in {
			return d.DeviceID, members
		}
	}

	if st, err := s.Devices.Get(id); err == nil && st.Zone != nil && st.Zone.Role == "member" && st.Zone.Master != "" {
		return st.Zone.Master, []string{id}
	}

	return id, nil
}

func (s *Server) setSpeakers(w http.ResponseWriter, r *http.Request) {
	var req SpeakersRequest
	if !decodeBody(w, r, &req) {
		return
	}

	id := chi.URLParam(r, "id")
	if _, err := s.Devices.Get(id); err != nil {
		writeErr(w, err)
		return
	}

	want := make([]string, 0, len(req.DeviceIDs))
	for _, d := range req.DeviceIDs {
		if !slices.Contains(want, d) {
			want = append(want, d)
		}
	}

	if len(want) == 0 {
		writeError(w, http.StatusBadRequest, errors.New("device_ids must name at least one speaker"))
		return
	}

	for _, d := range want {
		st, err := s.Devices.Get(d)
		if err != nil {
			writeErr(w, err)
			return
		}

		if !st.Online {
			writeError(w, http.StatusConflict, fmt.Errorf("%s is offline", st.Name))
			return
		}
	}

	s.logger().Info("control", "device", id, "action", "speakers", "speakers", want, "remote", clientAddr(r))

	master, err := s.applySpeakers(r.Context(), id, want)
	if err != nil {
		writeErr(w, err)
		return
	}

	_, members := s.zoneOf(master)

	playing := members
	if !s.Devices.Silent(master) {
		playing = append([]string{master}, members...)
	}

	writeJSON(w, http.StatusOK, SpeakersResult{Master: master, DeviceIDs: playing})
}

func (s *Server) applySpeakers(ctx context.Context, id string, want []string) (string, error) {
	master, members := s.zoneOf(id)

	mst, err := s.Devices.Get(master)
	if err != nil {
		return "", err
	}

	mc, err := s.Devices.Client(master)
	if err != nil {
		return "", err
	}

	// The leading speaker leaves while it plays an input (TV, AUX,
	// Bluetooth): only it can send that, so it keeps leading the zone and is
	// turned down to 0 instead. Checked before anything changes.
	silent := false

	if !slices.Contains(want, master) {
		err := s.movable(master, mst)

		switch {
		case errors.Is(err, errNotMovable):
			silent = true
		case err != nil:
			return "", err
		}
	}

	// The leading speaker leaves: end the zone, move the playback to the
	// first speaker named and build the zone around that one.
	if !silent && !slices.Contains(want, master) {
		for _, m := range members {
			if err := mc.RemoveZoneSlave(master, m, s.hostOf(m)); err != nil {
				return "", fmt.Errorf("remove %s: %w", m, err)
			}
		}

		if err := s.moveTo(ctx, master, mst, want[0], false); err != nil {
			return "", err
		}

		s.refreshAll(ctx, append([]string{master}, members...))

		master, members = want[0], nil

		if mst, err = s.Devices.RefreshNow(ctx, master); err != nil {
			return "", err
		}

		if mc, err = s.Devices.Client(master); err != nil {
			return "", err
		}
	}

	var add, drop []string

	if silent && !slices.ContainsFunc(want, func(d string) bool { return d != master }) {
		return "", fmt.Errorf("%w: choose another speaker", errBadRequest)
	}

	for _, d := range want {
		if d != master && !slices.Contains(members, d) {
			add = append(add, d)
		}
	}

	for _, m := range members {
		if !slices.Contains(want, m) {
			drop = append(drop, m)
		}
	}

	for _, d := range drop {
		if err := mc.RemoveZoneSlave(master, d, s.hostOf(d)); err != nil {
			return "", fmt.Errorf("remove %s: %w", d, err)
		}
	}

	if len(add) > 0 {
		req := models.NewZoneRequest(master)

		for _, m := range members {
			if !slices.Contains(drop, m) {
				req.AddMember(m, s.hostOf(m))
			}
		}

		for _, d := range add {
			st, err := s.Devices.Get(d)
			if err != nil {
				return "", err
			}

			// A joining speaker keeps its own volume within the safety rules.
			settled := s.capVolume(ctx, st)
			defer settled()

			s.Devices.Touch(d)
			req.AddMember(d, st.Host)
		}

		if err := mc.SetZone(req); err != nil {
			return "", fmt.Errorf("setZone on %s: %w", mst.Name, err)
		}
	}

	switch {
	case silent:
		if mst.Volume != nil && !s.Devices.Silent(master) {
			s.Devices.SilenceLeader(master, mst.Volume.Level)
		}

		if err := mc.SetVolume(0); err != nil {
			return "", err
		}
	case slices.Contains(want, master):
		if level, ok := s.Devices.Unsilence(master); ok {
			// The level it had before, within maximum and quiet hours.
			_ = mc.SetVolume(s.Safety.Limit(ctx, master, nil, level))
		}
	}

	s.refreshAll(ctx, append(append([]string{master}, add...), drop...))
	s.Hub.Publish(events.Event{Type: events.TypeGroups})

	return master, nil
}

// capVolume keeps a speaker that is about to play within the maximum and
// quiet hours while leaving its own level alone otherwise. A speaker in
// standby may ignore a volume set before it wakes up, so the returned
// function checks again for two seconds once playback was started.
func (s *Server) capVolume(ctx context.Context, st devices.State) func() {
	c, err := s.Devices.Client(st.DeviceID)
	if err != nil || st.Volume == nil {
		return func() {}
	}

	limit, _ := s.Safety.Max(ctx)
	if st.Volume.Level > limit {
		_ = c.SetVolume(limit)
	}

	return func() {
		go func() {
			for range 10 {
				if v, err := c.GetVolume(); err == nil && v.ActualVolume > limit {
					_ = c.SetVolume(limit)
				}

				time.Sleep(200 * time.Millisecond)
			}
		}()
	}
}

func (s *Server) hostOf(id string) string {
	if st, err := s.Devices.Get(id); err == nil {
		return st.Host
	}

	return ""
}

func (s *Server) refreshAll(ctx context.Context, ids []string) {
	for _, id := range ids {
		_, _ = s.Devices.RefreshNow(ctx, id)
	}
}

// ---- outgoing webhooks ----

func (s *Server) getWebhooks(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"webhooks": automation.LoadWebhooks(r.Context(), s.Store), "events": automation.HookEvents})
}

func (s *Server) putWebhooks(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Webhooks []automation.Webhook `json:"webhooks"`
	}
	if !decodeBody(w, r, &req) {
		return
	}

	if err := automation.SaveWebhooks(r.Context(), s.Store, req.Webhooks); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	s.getWebhooks(w, r)
}

func (s *Server) testWebhooks(w http.ResponseWriter, r *http.Request) {
	if s.Hooks == nil {
		writeError(w, http.StatusServiceUnavailable, errors.New("webhooks are not running"))
		return
	}

	n := s.Hooks.Send(r.Context(), automation.HookPayload{Event: automation.HookTest, Time: time.Now().UTC()})
	writeJSON(w, http.StatusOK, map[string]int{"sent": n})
}
