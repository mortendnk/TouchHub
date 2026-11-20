package api_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mortendnk/touchhub/server/internal/api"
	"github.com/mortendnk/touchhub/server/internal/devices"
	"github.com/mortendnk/touchhub/server/internal/fakedevice"
	"github.com/mortendnk/touchhub/server/internal/media"
	"github.com/mortendnk/touchhub/server/internal/safety"
)

func addBoth(e *env) (a, b devices.State) {
	e.t.Helper()
	e.must("POST", "/devices", map[string]string{"host": e.dev1.HTTPAddr()}, &a)
	e.must("POST", "/devices", map[string]string{"host": e.dev2.HTTPAddr()}, &b)

	return a, b
}

func TestSpeakerSettings(t *testing.T) {
	e := newEnv(t)
	d, _ := addBoth(e)
	id := "/devices/" + d.DeviceID

	var s devices.Settings
	e.must("GET", id+"/settings", nil, &s)

	if s.Clock == nil || s.Clock.Enabled || s.Clock.Format != "24" || s.AutoOff == nil || !*s.AutoOff || s.AuxName == nil || *s.AuxName != "AUX IN" {
		t.Fatalf("initial settings = %+v clock=%+v", s, s.Clock)
	}

	if s.Bluetooth == nil || s.Bluetooth.Ready || s.Bluetooth.MAC != "AA:AA:AA:AA:AA:A1" || s.Network == nil || s.Network.SSID != "FakeNet" || len(s.Components) == 0 {
		t.Fatalf("bluetooth/network = %+v %+v %v", s.Bluetooth, s.Network, s.Components)
	}

	on, off, bright, aux := true, false, 40, "Plattenspieler"
	e.must("PATCH", id+"/settings", api.SettingsRequest{ClockEnabled: &on, ClockFormat: "12", ClockBrightness: &bright, AutoOff: &off, AuxName: &aux, SyncClock: true}, &s)

	if !s.Clock.Enabled || s.Clock.Format != "12" || s.Clock.Brightness != 40 || *s.AutoOff || *s.AuxName != "Plattenspieler" {
		t.Fatalf("after patch = %+v clock=%+v", s, s.Clock)
	}

	if code := e.do("PATCH", id+"/settings", map[string]any{}, nil); code != http.StatusBadRequest {
		t.Fatalf("empty patch: %d", code)
	}

	if code := e.do("PATCH", id+"/settings", api.SettingsRequest{ClockFormat: "13"}, nil); code != http.StatusBadRequest {
		t.Fatalf("bad clock format: %d", code)
	}

	// The ST300 has no clock display.
	st300, err := fakedevice.Start(fakedevice.Config{Model: "ST300", DeviceID: "04A316000300", Name: "TV"})
	if err != nil {
		t.Fatal(err)
	}
	defer st300.Close()

	var tv devices.State
	e.must("POST", "/devices", map[string]string{"host": st300.HTTPAddr()}, &tv)

	if code := e.do("PATCH", "/devices/"+tv.DeviceID+"/settings", api.SettingsRequest{ClockEnabled: &on}, nil); code != http.StatusBadRequest {
		t.Fatalf("clock on ST300: %d", code)
	}
}

func TestBluetooth(t *testing.T) {
	e := newEnv(t)
	d, _ := addBoth(e)
	id := "/devices/" + d.DeviceID

	var st devices.State
	e.must("POST", id+"/bluetooth", api.BluetoothRequest{Action: "pair"}, &st)

	if st.NowPlaying == nil || st.NowPlaying.Source != "BLUETOOTH" {
		t.Fatalf("pairing should switch to Bluetooth: %+v", st.NowPlaying)
	}

	e.dev1.PairPhone()

	var s devices.Settings
	e.must("GET", id+"/settings", nil, &s)

	if !s.Bluetooth.Ready || !s.Bluetooth.Active {
		t.Fatalf("after pairing: %+v", s.Bluetooth)
	}

	e.must("POST", id+"/bluetooth", api.BluetoothRequest{Action: "clear"}, &st)
	e.must("GET", id+"/settings", nil, &s)

	if s.Bluetooth.Ready {
		t.Fatalf("after clear: %+v", s.Bluetooth)
	}

	if code := e.do("POST", id+"/bluetooth", api.BluetoothRequest{Action: "unpair-everything"}, nil); code != http.StatusBadRequest {
		t.Fatalf("unknown action: %d", code)
	}

	// The ST30 Series I has no Bluetooth.
	st30, err := fakedevice.Start(fakedevice.Config{Model: "ST30", DeviceID: "C0FFEE000030", Name: "Bad"})
	if err != nil {
		t.Fatal(err)
	}
	defer st30.Close()

	var old devices.State
	e.must("POST", "/devices", map[string]string{"host": st30.HTTPAddr()}, &old)

	if old.Profile.Has(devices.FeatureBluetooth) {
		t.Fatal("ST30 Series I must not offer Bluetooth")
	}

	if code := e.do("POST", "/devices/"+old.DeviceID+"/bluetooth", api.BluetoothRequest{Action: "pair"}, nil); code != http.StatusBadRequest {
		t.Fatalf("Bluetooth on ST30 Series I: %d", code)
	}
}

func TestRecentsAndCopyPresets(t *testing.T) {
	e := newEnv(t)
	a, b := addBoth(e)

	// A station from a foreign server in the history becomes a TouchHub station.
	foreign := "http://soundploy.example/v2/orion/station?data=eyJuYW1lIjoiUmFkaW8gQk9CISIsInN0cmVhbVVybCI6Imh0dHBzOi8vc3RyZWFtcy5yYWRpb2JvYi5kZS9ib2ItbGl2ZS9tcDMtMTkyLyIsImltYWdlVXJsIjoiIn0="
	e.dev1.Update(func(s *fakedevice.State) {
		s.Presets[0] = &fakedevice.Preset{ID: 1, Content: fakedevice.ContentItem{Source: "LOCAL_INTERNET_RADIO", Type: "stationurl", Location: foreign, ItemName: "orion station", IsPresetable: true}}
	})

	e.must("POST", "/devices/"+a.DeviceID+"/presets/1/play", nil, nil)
	e.must("POST", "/devices/"+a.DeviceID+"/source", map[string]string{"source": "AUX"}, nil)

	var items []api.RecentItem
	e.must("GET", "/devices/"+a.DeviceID+"/recents", nil, &items)

	if len(items) != 2 || items[0].Source != "AUX" || items[1].Name != "Radio BOB!" || !items[1].Playable {
		t.Fatalf("recents = %+v", items)
	}

	var st devices.State
	e.must("POST", "/devices/"+a.DeviceID+"/recents/play", map[string]int{"index": items[1].Index}, &st)

	if st.NowPlaying == nil || !strings.HasPrefix(st.NowPlaying.Location, "http://hub.test:8000/") {
		t.Fatalf("recent should play through TouchHub: %+v", st.NowPlaying)
	}

	// Copy presets: the foreign preset arrives re-pointed at TouchHub.
	var res []api.CopyPresetsResult
	e.must("POST", "/devices/"+a.DeviceID+"/presets/copy", api.CopyPresetsRequest{Targets: []string{b.DeviceID}}, &res)

	if len(res) != 1 || res[0].Copied != 1 || res[0].Error != "" {
		t.Fatalf("copy = %+v", res)
	}

	p := e.dev2.Snapshot().Presets[0]
	if p == nil || !strings.HasPrefix(p.Content.Location, "http://hub.test:8000/") {
		t.Fatalf("copied preset = %+v", p)
	}
}

func TestNotifyPartyAndQuietHours(t *testing.T) {
	e := newEnv(t)
	a, b := addBoth(e)

	vol := 95
	var st devices.State
	e.must("POST", "/devices/"+a.DeviceID+"/notify", api.NotifyRequest{Volume: &vol}, &st)

	waitFor(t, "gong", func() bool { return len(e.dev1.Snapshot().UPnPPlays) == 1 })

	if got := e.dev1.Snapshot().UPnPPlays[0]; !strings.HasPrefix(got, "http://hub.test:8000/media/chime.") {
		t.Fatalf("gong = %v", got)
	}

	e.dev1.FinishTrack()
	waitFor(t, "restore", func() bool { return e.dev1.Snapshot().Standby })

	if code := e.do("POST", "/devices/"+a.DeviceID+"/notify", api.NotifyRequest{URL: "https://example.invalid/x.mp3"}, nil); code != http.StatusBadRequest {
		t.Fatalf("https url: %d", code)
	}

	// The gong is served without API key.
	resp, err := http.Get(e.srv.URL + media.ChimePath)
	if err != nil {
		t.Fatal(err)
	}

	head, _ := io.ReadAll(io.LimitReader(resp.Body, 4))
	resp.Body.Close()

	if resp.StatusCode != http.StatusOK || string(head) != "RIFF" {
		t.Fatalf("chime: %d %q", resp.StatusCode, head)
	}

	e.must("POST", "/devices/"+a.DeviceID+"/party", nil, &st)

	if st.Zone == nil || st.Zone.Role != "master" || len(st.Zone.Members) == 0 {
		t.Fatalf("party zone = %+v", st.Zone)
	}

	_ = b

	// Quiet hours: default 22-07, max 20.
	var q struct {
		QuietHours safety.QuietHours `json:"quiet_hours"`
		Active     bool              `json:"active"`
	}
	e.must("GET", "/system/quiet-hours", nil, &q)

	if !q.QuietHours.Enabled || q.QuietHours.MaxVolume != 20 || q.Active {
		t.Fatalf("default quiet hours = %+v", q)
	}

	*e.clock = time.Date(2026, 11, 8, 23, 30, 0, 0, time.UTC)

	e.must("POST", "/devices/"+b.DeviceID+"/volume", map[string]int{"level": 5}, &st)
	e.must("POST", "/devices/"+b.DeviceID+"/volume", map[string]int{"delta": 18}, &st)

	if st.Volume.Level != 20 {
		t.Fatalf("night volume = %d, want 20", st.Volume.Level)
	}

	if code := e.do("PUT", "/system/quiet-hours", safety.QuietHours{Enabled: true, Start: "7:61", End: "8:00"}, nil); code != http.StatusBadRequest {
		t.Fatalf("bad time: %d", code)
	}

	// Enforcement turns down a speaker that was raised on the device itself.
	e.must("PUT", "/system/quiet-hours", safety.QuietHours{Enabled: true, Start: "22:00", End: "07:00", MaxVolume: 12, Enforce: true}, nil)
	e.dev2.Update(func(s *fakedevice.State) { s.Volume = 60 })
	e.must("POST", "/devices/"+b.DeviceID+"/refresh", nil, &st)

	if e.dev2.Snapshot().Volume != 12 {
		t.Fatalf("enforced volume = %d", e.dev2.Snapshot().Volume)
	}
}

func TestPlayPauseToggles(t *testing.T) {
	e := newEnv(t)
	d, _ := addBoth(e)
	id := "/devices/" + d.DeviceID

	e.must("POST", id+"/presets/1/play", nil, nil)
	e.dev1.Update(func(s *fakedevice.State) { s.Standby, s.PlayStatus = false, "PLAY_STATE" })
	e.must("POST", id+"/refresh", nil, nil)

	var st devices.State
	e.must("POST", id+"/key", map[string]string{"key": "PLAY_PAUSE"}, &st)

	if got := e.dev1.Snapshot().PlayStatus; got != "PAUSE_STATE" {
		t.Fatalf("after PLAY_PAUSE while playing: %s", got)
	}

	e.must("POST", id+"/key", map[string]string{"key": "PLAY_PAUSE"}, &st)

	if got := e.dev1.Snapshot().PlayStatus; got != "PLAY_STATE" {
		t.Fatalf("after PLAY_PAUSE while paused: %s", got)
	}
}

func TestHouseholdAccess(t *testing.T) {
	e := newEnv(t)
	d, _ := addBoth(e)
	none := map[string]string{}

	// Turn household access on for loopback.
	var acc api.AccessState
	e.must("PUT", "/system/access", api.AccessSettings{Household: true, Networks: []string{"127.0.0.0/8"}}, &acc)

	if !acc.Household || len(acc.Active) != 1 {
		t.Fatalf("access = %+v", acc)
	}

	var status api.AuthStatus
	e.doWith(e.client, none, "GET", "/auth/status", nil, &status)

	if !status.Authenticated || status.Role != "household" {
		t.Fatalf("status = %+v", status)
	}

	// Listening and operating work without login ...
	if code := e.doWith(e.client, none, "GET", "/devices", nil, nil); code != http.StatusOK {
		t.Fatalf("devices: %d", code)
	}

	if code := e.doWith(e.client, none, "POST", "/devices/"+d.DeviceID+"/volume", map[string]int{"level": 12}, nil); code != http.StatusOK {
		t.Fatalf("volume: %d", code)
	}

	// ... configuration does not.
	for _, c := range []struct{ method, path string }{
		{"PUT", "/devices/" + d.DeviceID + "/presets/1"},
		{"POST", "/devices/" + d.DeviceID + "/factory-reset"},
		{"GET", "/system/logs"},
		{"PUT", "/system/access"},
		{"POST", "/library/upload"},
	} {
		if code := e.doWith(e.client, none, c.method, c.path, map[string]string{}, nil); code != http.StatusForbidden {
			t.Errorf("%s %s without login: %d, want 403", c.method, c.path, code)
		}
	}

	if code := e.doWith(e.client, none, "POST", "/devices/"+d.DeviceID+"/bluetooth", api.BluetoothRequest{Action: "clear"}, nil); code != http.StatusForbidden {
		t.Errorf("bluetooth clear: %d", code)
	}

	// A wrong key is refused, not treated as household.
	if code := e.doWith(e.client, map[string]string{"X-API-Key": "th_wrong"}, "GET", "/devices", nil, nil); code != http.StatusUnauthorized {
		t.Errorf("wrong key: %d", code)
	}

	// Through a reverse proxy the client could be anywhere: login required.
	if code := e.doWith(e.client, map[string]string{"X-Forwarded-For": "203.0.113.9"}, "GET", "/devices", nil, nil); code != http.StatusUnauthorized {
		t.Errorf("proxied request: %d", code)
	}

	// Outside the trusted networks (guest Wi-Fi) as well.
	e.must("PUT", "/system/access", api.AccessSettings{Household: true, Networks: []string{"192.168.179.0/24"}}, &acc)

	if code := e.doWith(e.client, none, "GET", "/devices", nil, nil); code != http.StatusUnauthorized {
		t.Errorf("guest network: %d", code)
	}

	if code := e.do("PUT", "/system/access", api.AccessSettings{Household: true, Networks: []string{"0.0.0.0/0"}}, nil); code != http.StatusBadRequest {
		t.Errorf("open to all: %d", code)
	}
}

func TestStartVolumeAndWebhooks(t *testing.T) {
	e := newEnv(t)
	d, _ := addBoth(e)
	id := "/devices/" + d.DeviceID

	sv := 15
	var s devices.Settings
	e.must("PATCH", id+"/settings", api.SettingsRequest{StartVolume: &sv}, &s)

	if s.StartVolume != 15 {
		t.Fatalf("start volume = %d", s.StartVolume)
	}

	// Webhooks: a receiver records what arrives.
	got := make(chan string, 10)
	recv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p struct {
			Event string `json:"event"`
		}
		_ = json.NewDecoder(r.Body).Decode(&p)
		got <- p.Event
	}))
	defer recv.Close()

	if code := e.do("PUT", "/system/webhooks", map[string]any{"webhooks": []map[string]any{{"url": "ftp://x"}}}, nil); code != http.StatusBadRequest {
		t.Fatalf("ftp webhook: %d", code)
	}

	e.must("PUT", "/system/webhooks", map[string]any{"webhooks": []map[string]any{{"url": recv.URL, "events": []string{"power.on"}}}}, nil)

	var res map[string]int
	e.must("POST", "/system/webhooks/test", nil, &res)

	select {
	case ev := <-got:
		if ev != "test" || res["sent"] != 1 {
			t.Fatalf("test webhook: %s %v", ev, res)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("test webhook not received")
	}
}

func TestQuietHoursPartialUpdate(t *testing.T) {
	e := newEnv(t)

	// The app sent only the changed field; the rest must stay.
	var q struct {
		QuietHours safety.QuietHours `json:"quiet_hours"`
	}
	e.must("PUT", "/system/quiet-hours", map[string]bool{"enabled": false}, &q)

	if q.QuietHours.Enabled || q.QuietHours.Start != "22:00" || q.QuietHours.End != "07:00" || q.QuietHours.MaxVolume != 20 {
		t.Fatalf("partial update = %+v", q.QuietHours)
	}
}

func TestSpeakersJoinAndMove(t *testing.T) {
	e := newEnv(t)
	a, b := addBoth(e)

	var st struct {
		ID string `json:"id"`
	}
	e.must("POST", "/stations", map[string]string{"name": "Test FM", "stream_url": "http://example.invalid/test.mp3"}, &st)
	e.must("POST", "/devices/"+a.DeviceID+"/volume", map[string]int{"level": 30}, nil)
	e.must("POST", "/devices/"+b.DeviceID+"/volume", map[string]int{"level": 12}, nil)
	e.must("POST", "/devices/"+a.DeviceID+"/play", api.PlayRequest{StationID: st.ID}, nil)

	// Check the second speaker: both play as a zone led by the first.
	var res api.SpeakersResult
	e.must("POST", "/devices/"+a.DeviceID+"/speakers", api.SpeakersRequest{DeviceIDs: []string{a.DeviceID, b.DeviceID}}, &res)

	if z := e.dev1.Snapshot().Zone; z == nil || len(z.Members) != 1 || z.Members[0].DeviceID != b.DeviceID {
		t.Fatalf("zone = %+v", z)
	}

	if res.Master != a.DeviceID || len(res.DeviceIDs) != 2 {
		t.Fatalf("result = %+v", res)
	}

	// Uncheck the first: the second keeps playing on its own.
	e.must("POST", "/devices/"+b.DeviceID+"/speakers", api.SpeakersRequest{DeviceIDs: []string{b.DeviceID}}, &res)

	if res.Master != b.DeviceID || len(res.DeviceIDs) != 1 {
		t.Fatalf("result = %+v", res)
	}

	if z := e.dev1.Snapshot().Zone; z != nil && len(z.Members) > 0 {
		t.Fatalf("zone still formed: %+v", z)
	}

	if !e.dev1.Snapshot().Standby {
		t.Fatal("first speaker still on")
	}

	if p := e.dev2.Snapshot().Playing; p.Source != "LOCAL_INTERNET_RADIO" {
		t.Fatalf("second plays %+v", p)
	}

	// Every speaker keeps its own volume.
	if v1, v2 := e.dev1.Snapshot().Volume, e.dev2.Snapshot().Volume; v1 != 30 || v2 != 12 {
		t.Fatalf("volumes = %d, %d, want 30, 12", v1, v2)
	}

	// No speaker at all is refused.
	if code := e.do("POST", "/devices/"+b.DeviceID+"/speakers", api.SpeakersRequest{}, nil); code != http.StatusBadRequest {
		t.Fatalf("empty set: %d", code)
	}
}

func TestSpeakersInputLeaderStaysSilent(t *testing.T) {
	e := newEnv(t)
	a, b := addBoth(e)
	ida := "/devices/" + a.DeviceID

	e.must("POST", ida+"/volume", map[string]int{"level": 25}, nil)
	e.must("POST", ida+"/source", map[string]string{"source": "AUX", "source_account": "AUX"}, nil)
	e.must("POST", ida+"/speakers", api.SpeakersRequest{DeviceIDs: []string{a.DeviceID, b.DeviceID}}, nil)

	// Untick the first: AUX cannot move, so it keeps sending at volume 0.
	var res api.SpeakersResult
	e.must("POST", "/devices/"+b.DeviceID+"/speakers", api.SpeakersRequest{DeviceIDs: []string{b.DeviceID}}, &res)

	if res.Master != a.DeviceID || len(res.DeviceIDs) != 1 || res.DeviceIDs[0] != b.DeviceID {
		t.Fatalf("result = %+v", res)
	}

	snap := e.dev1.Snapshot()
	if snap.Zone == nil || len(snap.Zone.Members) != 1 || snap.Volume != 0 || snap.Standby {
		t.Fatalf("leader = zone %+v volume %d standby %v", snap.Zone, snap.Volume, snap.Standby)
	}

	var st devices.State
	e.must("GET", ida, nil, &st)

	if st.Zone == nil || !st.Zone.LeaderSilent {
		t.Fatalf("zone state = %+v", st.Zone)
	}

	// Tick it again: its volume comes back.
	e.must("POST", "/devices/"+b.DeviceID+"/speakers", api.SpeakersRequest{DeviceIDs: []string{b.DeviceID, a.DeviceID}}, nil)

	if v := e.dev1.Snapshot().Volume; v != 25 {
		t.Fatalf("volume after tick = %d", v)
	}
}

func TestRenameShowsAtOnce(t *testing.T) {
	e := newEnv(t)
	a, _ := addBoth(e)

	var st devices.State
	e.must("POST", "/devices/"+a.DeviceID+"/name", map[string]string{"name": "Küche"}, &st)

	if st.Name != "Küche" {
		t.Fatalf("name after rename = %q", st.Name)
	}

	var list []devices.State
	e.must("GET", "/devices", nil, &list)

	for _, d := range list {
		if d.DeviceID == a.DeviceID && d.Name != "Küche" {
			t.Fatalf("listed name = %q", d.Name)
		}
	}
}

func TestWiFiRefusedOnCable(t *testing.T) {
	e := newEnv(t)

	st30, err := fakedevice.Start(fakedevice.Config{Model: "ST30", DeviceID: "C0FFEE000031", Name: "Bad", Wired: true, HTTPListen: "127.0.0.74:0", UPnPListen: "127.0.0.74:8091"})
	if err != nil {
		t.Fatal(err)
	}
	defer st30.Close()

	var d devices.State
	e.must("POST", "/devices", map[string]string{"host": st30.HTTPAddr()}, &d)

	if code := e.do("POST", "/devices/"+d.DeviceID+"/wifi", api.WiFiRequest{SSID: "Heim", Password: "geheim123", Confirm: true}, nil); code != http.StatusConflict {
		t.Fatalf("wifi on cable: %d", code)
	}

	if p := st30.Snapshot().Extras.WiFiProfiles; len(p) != 0 {
		t.Fatalf("profile sent anyway: %v", p)
	}

	var s devices.Settings
	e.must("GET", "/devices/"+d.DeviceID+"/settings", nil, &s)

	if s.Network == nil || !s.Network.Wired {
		t.Fatalf("network = %+v", s.Network)
	}
}
