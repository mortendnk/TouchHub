package api_test

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mortendnk/touchhub/server/internal/api"
	"github.com/mortendnk/touchhub/server/internal/devices"
	"github.com/mortendnk/touchhub/server/internal/fakedevice"
	"github.com/mortendnk/touchhub/server/internal/library"
)

func (e *env) upload(dir string, files map[string]string) int {
	e.t.Helper()

	var buf bytes.Buffer

	mw := multipart.NewWriter(&buf)
	for name, content := range files {
		fw, _ := mw.CreateFormFile("file", name)
		_, _ = io.WriteString(fw, content)
	}

	_ = mw.Close()

	req, _ := http.NewRequest(http.MethodPost, e.srv.URL+"/api/v1/library/upload?dir="+dir, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-API-Key", e.key)

	resp, err := e.client.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}

	resp.Body.Close()

	return resp.StatusCode
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()

	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if cond() {
			return
		}
	}

	t.Fatalf("timeout waiting for %s", what)
}

func TestLibraryAndQueue(t *testing.T) {
	e := newEnv(t)
	d, _ := addBoth(e)

	e.must("POST", "/library/folder", map[string]string{"name": "Album"}, nil)

	if code := e.upload("Album", map[string]string{"01 One.mp3": "a", "02 Two.mp3": "b", "03 Three.mp3": "c"}); code != http.StatusOK {
		t.Fatalf("upload: %d", code)
	}

	if code := e.upload("Album", map[string]string{"notes.txt": "x"}); code != http.StatusBadRequest {
		t.Fatalf("text upload: %d", code)
	}

	var sources []library.Source
	e.must("GET", "/library/sources", nil, &sources)

	if len(sources) != 1 || sources[0].ID != "local" {
		t.Fatalf("sources = %+v", sources)
	}

	var items []library.Item
	e.must("GET", "/library/browse?source=local&id=Album", nil, &items)

	if len(items) != 3 || items[1].Title != "Two" {
		t.Fatalf("items = %+v", items)
	}

	id := "/devices/" + d.DeviceID

	var st devices.State
	e.must("POST", id+"/library/play", api.LibraryPlayRequest{Source: "local", Container: "Album", Item: items[1].ID}, &st)

	plays := func() []string { return e.dev1.Snapshot().UPnPPlays }
	if p := plays(); len(p) != 1 || !strings.Contains(p[0], "02%20Two.mp3") || e.dev1.Snapshot().AVTitle != "Two" {
		t.Fatalf("first play = %v title %q", p, e.dev1.Snapshot().AVTitle)
	}

	var q library.QueueState
	e.must("GET", id+"/queue", nil, &q)

	if !q.Active || q.Position != 1 || len(q.Tracks) != 3 {
		t.Fatalf("queue = %+v", q)
	}

	// The track ends: the next one starts by itself.
	time.Sleep(120 * time.Millisecond)
	e.dev1.FinishTrack()
	waitFor(t, "next track", func() bool { return len(plays()) == 2 })

	if !strings.Contains(plays()[1], "03%20Three.mp3") {
		t.Fatalf("second play = %v", plays())
	}

	// The transport button "previous" goes back in the queue.
	e.must("POST", id+"/key", map[string]string{"key": "PREV_TRACK"}, nil)

	if p := plays(); len(p) != 3 || !strings.Contains(p[2], "02%20Two.mp3") {
		t.Fatalf("prev = %v", p)
	}

	e.must("POST", id+"/queue", map[string]string{"action": "stop"}, nil)
	e.must("GET", id+"/queue", nil, &q)

	if q.Active {
		t.Fatal("queue still active after stop")
	}

	// Speakers fetch the files through signed links without API key.
	link := plays()[0]
	if !strings.HasPrefix(link, "http://hub.test:8000/media/library/") {
		t.Fatalf("link = %s", link)
	}

	e.must("DELETE", "/library/item?id=Album/01%20One.mp3", nil, nil)

	if _, err := os.Stat(filepath.Join(e.lib.Local.Dir, "Album", "01 One.mp3")); !os.IsNotExist(err) {
		t.Fatal("file not deleted")
	}
}

func TestAnnouncementRestoresState(t *testing.T) {
	e := newEnv(t)
	d, _ := addBoth(e)

	// The speaker is in standby at volume 30: the gong plays, then standby again.
	vol := 12
	e.must("POST", "/devices/"+d.DeviceID+"/notify", api.NotifyRequest{Volume: &vol}, nil)

	waitFor(t, "gong over UPnP", func() bool { return len(e.dev1.Snapshot().UPnPPlays) == 1 })

	if got := e.dev1.Snapshot().UPnPPlays[0]; !strings.HasPrefix(got, "http://hub.test:8000/media/chime.") {
		t.Fatalf("clip = %s", got)
	}

	if v := e.dev1.Snapshot().Volume; v != 12 {
		t.Fatalf("announcement volume = %d", v)
	}

	e.dev1.FinishTrack()
	waitFor(t, "restore", func() bool { s := e.dev1.Snapshot(); return s.Standby && s.Volume == 30 })

	// Several speakers at once (doorbell webhook).
	var res map[string][]string
	if code := e.do("POST", "/announce", api.AnnounceRequest{}, &res); code != http.StatusAccepted || len(res["devices"]) != 2 {
		t.Fatalf("announce all: %d %v", code, res)
	}
}

func TestTuneInRecents(t *testing.T) {
	e := newEnv(t)
	d, _ := addBoth(e)

	e.dev1.Update(func(s *fakedevice.State) {
		s.Extras.Recents = []fakedevice.ContentItem{{Source: "TUNEIN", Type: "stationurl", Location: "/v1/playback/station/s84203", ItemName: "bigFM", IsPresetable: true}}
	})

	var items []api.RecentItem
	e.must("GET", "/devices/"+d.DeviceID+"/recents", nil, &items)

	if len(items) != 1 || !items[0].Playable {
		t.Fatalf("recents = %+v", items)
	}

	var st devices.State
	e.must("POST", "/devices/"+d.DeviceID+"/recents/play", map[string]int{"index": items[0].Index}, &st)

	if st.NowPlaying == nil || st.NowPlaying.StationID == "" {
		t.Fatalf("TuneIn station should play through TouchHub: %+v", st.NowPlaying)
	}
}

func TestStereoWiFiResetFirmware(t *testing.T) {
	e := newEnv(t)
	kitchen, _ := addBoth(e)

	start := func(id, name string) devices.State {
		d, err := fakedevice.Start(fakedevice.Config{Model: "ST10", DeviceID: id, Name: name})
		if err != nil {
			t.Fatal(err)
		}

		t.Cleanup(d.Close)

		var st devices.State
		e.must("POST", "/devices", map[string]string{"host": d.HTTPAddr()}, &st)

		return st
	}

	left, right := start("B0000000000L", "Links"), start("B0000000000R", "Rechts")

	e.must("POST", "/devices/"+left.DeviceID+"/stereo", api.StereoRequest{Right: right.DeviceID}, nil)

	var pair api.StereoState
	e.must("GET", "/devices/"+left.DeviceID+"/stereo", nil, &pair)

	if !pair.Paired || pair.Left != left.DeviceID || pair.Right != right.DeviceID {
		t.Fatalf("pair = %+v", pair)
	}

	e.must("DELETE", "/devices/"+left.DeviceID+"/stereo", nil, nil)
	e.must("GET", "/devices/"+left.DeviceID+"/stereo", nil, &pair)

	if pair.Paired {
		t.Fatal("pair not removed")
	}

	if code := e.do("POST", "/devices/"+kitchen.DeviceID+"/stereo", api.StereoRequest{Right: right.DeviceID}, nil); code != http.StatusBadRequest {
		t.Fatalf("ST20 stereo: %d", code)
	}

	// Wi-Fi needs the confirmation.
	k := "/devices/" + kitchen.DeviceID
	if code := e.do("POST", k+"/wifi", api.WiFiRequest{SSID: "Gast", Password: "geheim123"}, nil); code != http.StatusBadRequest {
		t.Fatalf("wifi without confirm: %d", code)
	}

	e.must("POST", k+"/wifi", api.WiFiRequest{SSID: "Gast", Password: "geheim123", Confirm: true}, nil)

	if p := e.dev1.Snapshot().Extras.WiFiProfiles; len(p) != 1 || p[0] != "Gast" {
		t.Fatalf("wifi profiles = %v", p)
	}

	// Factory reset needs the exact name.
	if code := e.do("POST", k+"/factory-reset", api.FactoryResetRequest{ConfirmName: "kitchen"}, nil); code != http.StatusBadRequest {
		t.Fatalf("reset with wrong name: %d", code)
	}

	e.must("POST", k+"/factory-reset", api.FactoryResetRequest{ConfirmName: "Kitchen"}, nil)

	if e.dev1.Snapshot().Extras.FactoryResets != 1 {
		t.Fatal("factory reset not sent")
	}

	// Firmware: approval needs the confirmation word and a file.
	if err := os.WriteFile(filepath.Join(e.fwDir, "st20.stu"), []byte("fw"), 0o600); err != nil {
		t.Fatal(err)
	}

	if code := e.do("POST", "/firmware/approve", api.FirmwareApproveRequest{DeviceID: kitchen.DeviceID, File: "st20.stu"}, nil); code != http.StatusBadRequest {
		t.Fatalf("approve without confirm: %d", code)
	}

	var fw api.FirmwareState
	e.must("POST", "/firmware/approve", api.FirmwareApproveRequest{DeviceID: kitchen.DeviceID, File: "st20.stu", Confirm: "UPDATE"}, &fw)

	if len(fw.Files) != 1 || len(fw.Approvals) != 1 || fw.Approvals[0].DeviceID != kitchen.DeviceID {
		t.Fatalf("firmware = %+v", fw)
	}

	e.must("DELETE", "/firmware/"+kitchen.DeviceID, nil, &fw)

	if len(fw.Approvals) != 0 {
		t.Fatalf("revoke = %+v", fw)
	}
}

func TestQueueModesAndHandoff(t *testing.T) {
	e := newEnv(t)
	a, b := addBoth(e)

	if code := e.upload("", map[string]string{"1 A.mp3": "a", "2 B.mp3": "b"}); code != http.StatusOK {
		t.Fatalf("upload: %d", code)
	}

	ida := "/devices/" + a.DeviceID
	e.must("POST", ida+"/library/play", api.LibraryPlayRequest{Source: "local", Container: ""}, nil)

	e.must("POST", ida+"/queue", map[string]string{"action": "repeat_one"}, nil)
	e.must("POST", ida+"/key", map[string]string{"key": "SHUFFLE_ON"}, nil)

	var q library.QueueState
	e.must("GET", ida+"/queue", nil, &q)

	if q.Repeat != "one" || !q.Shuffle || len(q.Tracks) != 2 {
		t.Fatalf("queue = %+v", q)
	}

	// Repeat one: the same track starts again at its end.
	time.Sleep(120 * time.Millisecond)
	e.dev1.FinishTrack()
	waitFor(t, "repeat", func() bool { return len(e.dev1.Snapshot().UPnPPlays) == 2 })

	if p := e.dev1.Snapshot().UPnPPlays; p[0] != p[1] {
		t.Fatalf("repeat one played %v", p)
	}

	// Hand the queue over to the other speaker: same track, first one off.
	e.must("POST", ida+"/handoff", api.HandoffRequest{To: b.DeviceID}, nil)

	if p := e.dev2.Snapshot().UPnPPlays; len(p) != 1 || p[0] != e.dev1.Snapshot().UPnPPlays[1] {
		t.Fatalf("handoff played %v", p)
	}

	if !e.dev1.Snapshot().Standby {
		t.Fatal("first speaker still on after handoff")
	}

	e.must("GET", "/devices/"+b.DeviceID+"/queue", nil, &q)

	if !q.Active || q.Repeat != "one" {
		t.Fatalf("moved queue = %+v", q)
	}
}

func TestHandoffRadioToSpeakerWithoutRadioSource(t *testing.T) {
	e := newEnv(t)
	a, _ := addBoth(e)

	st300, err := fakedevice.Start(fakedevice.Config{Model: "ST300", DeviceID: "04A316000301", Name: "TV", HTTPListen: "127.0.0.73:0", UPnPListen: "127.0.0.73:8091"})
	if err != nil {
		t.Fatal(err)
	}
	defer st300.Close()

	var tv devices.State
	e.must("POST", "/devices", map[string]string{"host": st300.HTTPAddr()}, &tv)

	var st struct {
		ID string `json:"id"`
	}
	e.must("POST", "/stations", map[string]string{"name": "Test FM", "stream_url": "http://example.invalid/test.mp3"}, &st)
	e.must("POST", "/devices/"+a.DeviceID+"/play", api.PlayRequest{StationID: st.ID}, nil)
	e.must("POST", "/devices/"+a.DeviceID+"/handoff", api.HandoffRequest{To: tv.DeviceID}, nil)

	if p := st300.Snapshot().UPnPPlays; len(p) != 1 || p[0] != "http://hub.test:8000/stream/"+st.ID {
		t.Fatalf("ST300 played %v", p)
	}
}
