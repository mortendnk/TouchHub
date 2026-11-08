package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/gorilla/websocket"
	"gopkg.in/yaml.v3"

	"github.com/mortendnk/touchhub/server/internal/api"
	"github.com/mortendnk/touchhub/server/internal/automation"
	"github.com/mortendnk/touchhub/server/internal/devices"
	"github.com/mortendnk/touchhub/server/internal/events"
	"github.com/mortendnk/touchhub/server/internal/fakedevice"
	"github.com/mortendnk/touchhub/server/internal/library"
	"github.com/mortendnk/touchhub/server/internal/media"
	"github.com/mortendnk/touchhub/server/internal/safety"
	"github.com/mortendnk/touchhub/server/internal/store"
)

type env struct {
	t      *testing.T
	srv    *httptest.Server
	key    string
	client *http.Client
	dev1   *fakedevice.Device
	dev2   *fakedevice.Device
	guard  *safety.Guard
	clock  *time.Time // what the guard believes is now; noon by default
	lib    *library.Library
	fwDir  string
}

func newEnv(t *testing.T) *env {
	t.Helper()

	st, err := store.Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = st.Close() })

	// UPnP is always addressed on port 8091, so each fake gets its own
	// loopback address.
	start := func(id, name, ip string) *fakedevice.Device {
		d, err := fakedevice.Start(fakedevice.Config{Model: "ST20", DeviceID: id, Name: name, HTTPListen: ip + ":0", UPnPListen: ip + ":8091"})
		if err != nil {
			t.Fatal(err)
		}

		t.Cleanup(d.Close)

		return d
	}

	dev1 := start("AAAAAAAAAAA1", "Kitchen", "127.0.0.71")
	dev2 := start("AAAAAAAAAAA2", "Bath", "127.0.0.72")

	rb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `[{"name":"Test FM","url_resolved":"http://example.invalid/test","codec":"MP3","bitrate":128}]`)
	}))
	t.Cleanup(rb.Close)

	hub := events.NewHub()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	mgr := &devices.Manager{Store: st, Hub: hub, DiscoverInterval: -1, PollInterval: time.Hour, NoWebSocket: true}
	if err := mgr.Start(ctx); err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	guard := &safety.Guard{Store: st, Location: time.UTC, MaxVolume: 80, MaxVolumeStep: 20, Now: func() time.Time { return now }}
	mgr.Safety = guard

	tunein := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/Tune.ashx") {
			_, _ = io.WriteString(w, `{"head":{"status":"200"},"body":[{"element":"audio","url":"http://stream.example.invalid/bigfm.mp3","media_type":"mp3"}]}`)
			return
		}

		_, _ = io.WriteString(w, `{"head":{"status":"200"},"body":[{"element":"station","name":"bigFM","logo":"http://example.invalid/logo.png"}]}`)
	}))
	t.Cleanup(tunein.Close)

	lib := &library.Library{
		Local:  &library.Local{Dir: t.TempDir(), PublicURL: "http://hub.test:8000", Secret: []byte("test")},
		Search: func(context.Context) ([]library.Server, error) { return nil, nil },
	}
	fwDir := t.TempDir()

	r := chi.NewRouter()
	(&api.Server{
		Library: lib, Player: &library.Player{Devices: mgr, Poll: 50 * time.Millisecond}, MaxUploadBytes: 1 << 20,
		Hooks:  &automation.Notifier{Store: st, Hub: hub},
		TuneIn: &media.TuneIn{BaseURL: tunein.URL}, FirmwareDir: fwDir,
		Scenes: &automation.Runner{Devices: mgr, Store: st, PublicURL: "http://hub.test:8000", WakeDelay: time.Millisecond, Safety: guard},
		Store:  st, Devices: mgr, Hub: hub, Radio: &media.RadioBrowser{BaseURL: rb.URL},
		Streams: &media.StreamProxy{Store: st, Titles: &media.TitleBoard{}}, PublicURL: "http://hub.test:8000", Version: "test",
		Safety: guard,
	}).Mount(r)

	r.Get(media.ChimePath, media.ServeChime)

	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)

	// Tests run on 127.0.0.1, which counts as home network; household
	// access is switched off unless a test turns it on.
	if err := st.SetSetting(ctx, "access", `{"household":false}`); err != nil {
		t.Fatal(err)
	}

	key, err := api.EnsureAPIKey(ctx, st)
	if err != nil {
		t.Fatal(err)
	}

	return &env{t: t, srv: srv, key: key, client: srv.Client(), dev1: dev1, dev2: dev2, guard: guard, clock: &now, lib: lib, fwDir: fwDir}
}

// do sends a request with the admin key and decodes the JSON answer.
func (e *env) do(method, path string, body, out any) int {
	e.t.Helper()

	return e.doWith(e.client, map[string]string{"X-API-Key": e.key}, method, path, body, out)
}

func (e *env) doWith(c *http.Client, headers map[string]string, method, path string, body, out any) int {
	e.t.Helper()

	var rd io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rd = bytes.NewReader(raw)
	}

	req, _ := http.NewRequestWithContext(context.Background(), method, e.srv.URL+"/api/v1"+path, rd)
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := c.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()

	data, _ := io.ReadAll(resp.Body)
	if out != nil && resp.StatusCode < 300 {
		if err := json.Unmarshal(data, out); err != nil {
			e.t.Fatalf("%s %s: decode %q: %v", method, path, data, err)
		}
	}

	return resp.StatusCode
}

func (e *env) must(method, path string, body, out any) {
	e.t.Helper()

	if code := e.do(method, path, body, out); code >= 300 {
		e.t.Fatalf("%s %s: status %d", method, path, code)
	}
}

func TestAuth(t *testing.T) {
	e := newEnv(t)

	if code := e.doWith(e.client, nil, "GET", "/devices", nil, nil); code != http.StatusUnauthorized {
		t.Fatalf("no key: %d", code)
	}

	var status api.AuthStatus

	e.doWith(e.client, nil, "GET", "/auth/status", nil, &status)

	if !status.SetupRequired || status.Authenticated {
		t.Fatalf("status = %+v", status)
	}

	jar, _ := cookiejar.New(nil)
	browser := &http.Client{Jar: jar}

	if code := e.doWith(browser, nil, "POST", "/auth/setup", api.SetupRequest{APIKey: "th_wrong", Password: "secret123"}, nil); code != http.StatusUnauthorized {
		t.Fatalf("setup with wrong key: %d", code)
	}

	if code := e.doWith(browser, nil, "POST", "/auth/setup", api.SetupRequest{APIKey: e.key, Password: "short"}, nil); code != http.StatusBadRequest {
		t.Fatalf("short password: %d", code)
	}

	if code := e.doWith(browser, nil, "POST", "/auth/setup", api.SetupRequest{APIKey: e.key, Password: "secret123"}, nil); code != http.StatusOK {
		t.Fatalf("setup: %d", code)
	}

	if code := e.doWith(browser, nil, "POST", "/auth/setup", api.SetupRequest{APIKey: e.key, Password: "other1234"}, nil); code != http.StatusConflict {
		t.Fatalf("second setup: %d", code)
	}

	if code := e.doWith(browser, nil, "GET", "/devices", nil, nil); code != http.StatusOK {
		t.Fatalf("session: %d", code)
	}

	if code := e.doWith(browser, map[string]string{"Origin": "http://evil.example"}, "POST", "/devices/discover", nil, nil); code != http.StatusForbidden {
		t.Fatalf("cross-origin write with cookie: %d", code)
	}

	anon := &http.Client{}
	if code := e.doWith(anon, nil, "POST", "/auth/login", map[string]string{"password": "wrong-one"}, nil); code != http.StatusUnauthorized {
		t.Fatalf("wrong password: %d", code)
	}

	// Client keys: created once, usable, revocable.
	var created api.NewAPIKey

	e.must("POST", "/apikeys", map[string]string{"name": "phone"}, &created)

	if !strings.HasPrefix(created.Key, "th_") {
		t.Fatalf("key = %+v", created)
	}

	if code := e.doWith(anon, map[string]string{"Authorization": "Bearer " + created.Key}, "GET", "/devices", nil, nil); code != http.StatusOK {
		t.Fatalf("client key: %d", code)
	}

	e.must("DELETE", "/apikeys/"+itoa(created.ID), nil, nil)

	if code := e.doWith(anon, map[string]string{"X-API-Key": created.Key}, "GET", "/devices", nil, nil); code != http.StatusUnauthorized {
		t.Fatalf("revoked key: %d", code)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func TestDeviceControlPresetsAndGroups(t *testing.T) {
	e := newEnv(t)

	var d1, d2 devices.State

	e.must("POST", "/devices", map[string]string{"host": e.dev1.HTTPAddr()}, &d1)
	e.must("POST", "/devices", map[string]string{"host": e.dev2.HTTPAddr()}, &d2)

	if d1.DeviceID != "AAAAAAAAAAA1" || d1.Name != "Kitchen" || !d1.Online || d1.Profile.Key != "st20" {
		t.Fatalf("device 1 = %+v", d1)
	}

	var list []devices.State

	e.must("GET", "/devices", nil, &list)

	if len(list) != 2 || list[0].Name != "Bath" {
		t.Fatalf("list = %+v", list)
	}

	// Radio search, save a result as favorite, put it on preset 2, play it.
	var found []store.Station

	e.must("GET", "/radio/search?name=test", nil, &found)

	if len(found) != 1 || found[0].Name != "Test FM" {
		t.Fatalf("search = %+v", found)
	}

	found[0].Favorite = true

	var saved api.StationView

	e.must("POST", "/stations", found[0], &saved)

	if saved.ID != found[0].ID || !saved.Favorite || saved.ProxyURL != "http://hub.test:8000/stream/"+saved.ID {
		t.Fatalf("saved = %+v", saved)
	}

	id := "/devices/" + d1.DeviceID

	var st devices.State

	e.must("PUT", id+"/presets/2", api.PresetRequest{StationID: saved.ID}, &st)

	if p := presetSlot(st, 2); p == nil || p.StationID != saved.ID || p.Name != "Test FM" {
		t.Fatalf("preset 2 = %+v", st.Presets)
	}

	e.must("POST", id+"/presets/2/play", nil, &st)

	if st.NowPlaying == nil || st.NowPlaying.Standby || st.NowPlaying.StationID != saved.ID {
		t.Fatalf("now playing = %+v", st.NowPlaying)
	}

	if code := e.do("DELETE", "/stations/"+saved.ID, nil, nil); code != http.StatusConflict {
		t.Fatalf("deleting a station on a preset: %d", code)
	}

	level := 37
	e.must("POST", id+"/volume", api.VolumeRequest{Level: &level}, &st)

	if st.Volume == nil || st.Volume.Level != 37 {
		t.Fatalf("volume = %+v", st.Volume)
	}

	// Safety: one request raises by at most MaxVolumeStep, never above MaxVolume.
	level = 100
	e.must("POST", id+"/volume", api.VolumeRequest{Level: &level}, &st)

	if st.Volume.Level != 57 {
		t.Fatalf("jump to 100 from 37 should stop at 57, got %d", st.Volume.Level)
	}

	e.must("POST", id+"/volume", api.VolumeRequest{Level: &level}, &st)
	e.must("POST", id+"/volume", api.VolumeRequest{Level: &level}, &st)

	if st.Volume.Level != 80 {
		t.Fatalf("volume above MaxVolume: %d", st.Volume.Level)
	}

	level = 10
	e.must("POST", id+"/volume", api.VolumeRequest{Level: &level}, &st)

	if st.Volume.Level != 10 {
		t.Fatalf("lowering must never be limited, got %d", st.Volume.Level)
	}

	e.must("POST", id+"/power", map[string]bool{"on": false}, &st)

	if !st.NowPlaying.Standby {
		t.Fatalf("power off: %+v", st.NowPlaying)
	}

	if code := e.do("POST", id+"/key", map[string]string{"key": "REBOOT"}, nil); code != http.StatusBadRequest {
		t.Fatalf("unknown key: %d", code)
	}

	e.must("DELETE", id+"/presets/2", nil, &st)

	if presetSlot(st, 2) != nil {
		t.Fatalf("preset 2 still set: %+v", st.Presets)
	}

	// Groups.
	var g api.GroupView

	e.must("POST", "/groups", store.Group{Name: "Downstairs", MasterID: d1.DeviceID, Members: []string{d2.DeviceID, d1.DeviceID}, Persistent: true}, &g)

	if len(g.Members) != 1 || g.Formed {
		t.Fatalf("group = %+v", g)
	}

	e.must("POST", "/groups/"+itoa(g.ID)+"/apply", nil, &g)

	if !g.Formed || !g.Active {
		t.Fatalf("applied group = %+v", g)
	}

	if z := e.dev1.Snapshot().Zone; z == nil || len(z.Members) != 1 || z.Members[0].DeviceID != d2.DeviceID {
		t.Fatalf("fake zone = %+v", z)
	}

	e.must("POST", "/groups/"+itoa(g.ID)+"/dissolve", nil, &g)

	if g.Formed || g.Active {
		t.Fatalf("dissolved group = %+v", g)
	}

	if z := e.dev1.Snapshot().Zone; z != nil && len(z.Members) > 0 {
		t.Fatalf("zone not dissolved: %+v", z)
	}
}

func presetSlot(st devices.State, slot int) *devices.PresetSummary {
	for i := range st.Presets {
		if st.Presets[i].Slot == slot {
			return &st.Presets[i]
		}
	}

	return nil
}

func TestEventsWebSocket(t *testing.T) {
	e := newEnv(t)

	e.must("POST", "/devices", map[string]string{"host": e.dev1.HTTPAddr()}, nil)

	url := "ws" + strings.TrimPrefix(e.srv.URL, "http") + "/api/v1/events"

	if _, resp, err := websocket.DefaultDialer.Dial(url, nil); err == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("events without key should be refused, err=%v", err)
	}

	conn, _, err := websocket.DefaultDialer.Dial(url, http.Header{"X-API-Key": {e.key}})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))

	var ev events.Event
	if err := conn.ReadJSON(&ev); err != nil || ev.Type != events.TypeDeviceState || ev.DeviceID != "AAAAAAAAAAA1" {
		t.Fatalf("initial event = %+v, %v", ev, err)
	}

	// A change made through the API is announced.
	level := 12
	e.must("POST", "/devices/AAAAAAAAAAA1/volume", api.VolumeRequest{Level: &level}, nil)

	for {
		if err := conn.ReadJSON(&ev); err != nil {
			t.Fatal(err)
		}

		if ev.Type == events.TypeDeviceState {
			raw, _ := json.Marshal(ev.Data)

			var st devices.State
			_ = json.Unmarshal(raw, &st)

			if st.Volume != nil && st.Volume.Level == 12 {
				return
			}
		}
	}
}

// TestOpenAPICoversRoutes keeps openapi.yaml and the router in sync.
func TestOpenAPICoversRoutes(t *testing.T) {
	var spec struct {
		OpenAPI string                    `yaml:"openapi"`
		Paths   map[string]map[string]any `yaml:"paths"`
	}

	if err := yaml.Unmarshal(api.OpenAPI, &spec); err != nil {
		t.Fatal(err)
	}

	if spec.OpenAPI != "3.1.0" {
		t.Errorf("openapi = %q", spec.OpenAPI)
	}

	r := chi.NewRouter()
	(&api.Server{}).Mount(r)

	seen := map[string]bool{}

	err := chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		path := strings.TrimPrefix(strings.TrimSuffix(route, "/"), "/api/v1")
		key := strings.ToLower(method) + " " + path
		seen[key] = true

		ops, ok := spec.Paths[path]
		if !ok {
			t.Errorf("route %s %s missing in openapi.yaml", method, path)
			return nil
		}

		if _, ok := ops[strings.ToLower(method)]; !ok {
			t.Errorf("operation %s %s missing in openapi.yaml", method, path)
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	for path, ops := range spec.Paths {
		for method := range ops {
			if method == "parameters" {
				continue
			}

			if !seen[method+" "+path] {
				t.Errorf("openapi.yaml documents %s %s, but the router has no such route", method, path)
			}
		}
	}
}

func TestRadioOnSpeakerWithoutInternetRadioSource(t *testing.T) {
	e := newEnv(t)

	// The real ST300 lists no LOCAL_INTERNET_RADIO before migration.
	// UPnP is always addressed on port 8091, so give the fake its own
	// loopback address with that port.
	st300, err := fakedevice.Start(fakedevice.Config{
		Model: "ST300", DeviceID: "04A316000300", Name: "Wohnzimmer",
		HTTPListen: "127.0.0.77:0", UPnPListen: "127.0.0.77:8091",
	})
	if err != nil {
		t.Fatal(err)
	}
	defer st300.Close()

	var d devices.State

	e.must("POST", "/devices", map[string]string{"host": st300.HTTPAddr()}, &d)

	var saved api.StationView

	e.must("POST", "/stations", store.Station{Name: "Test FM", StreamURL: "http://example.invalid/test"}, &saved)

	if code := e.do("PUT", "/devices/"+d.DeviceID+"/presets/1", api.PresetRequest{StationID: saved.ID}, nil); code != http.StatusBadRequest {
		t.Fatalf("preset with a radio station on a speaker without radio source: %d", code)
	}

	var st devices.State

	e.must("POST", "/devices/"+d.DeviceID+"/play", api.PlayRequest{StationID: saved.ID}, &st)

	if st.NowPlaying == nil || st.NowPlaying.Source != "UPNP" || !strings.HasSuffix(st.NowPlaying.Location, "/stream/"+saved.ID) {
		t.Fatalf("expected UPnP playback of the stream proxy URL, got %+v", st.NowPlaying)
	}
}

func TestMetricsNeedKey(t *testing.T) {
	e := newEnv(t)
	_ = e
	r := chi.NewRouter()
	st, err := store.Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	mgr := &devices.Manager{Store: st, Hub: events.NewHub(), DiscoverInterval: -1}
	(&api.Server{Store: st, Devices: mgr, Hub: events.NewHub(), Metrics: true}).Mount(r)
	srv := httptest.NewServer(r)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("metrics without key: %d", resp.StatusCode)
	}

	key, _ := api.EnsureAPIKey(context.Background(), st)
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL+"/metrics", nil)
	req.Header.Set("Authorization", "Bearer "+key)

	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "touchhub_devices 0") {
		t.Fatalf("metrics: %d %s", resp.StatusCode, body)
	}
}
