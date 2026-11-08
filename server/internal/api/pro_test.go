package api_test

import (
	"net/http"
	"testing"

	"github.com/mortendnk/touchhub/server/internal/api"
	"github.com/mortendnk/touchhub/server/internal/devices"
	"github.com/mortendnk/touchhub/server/internal/fakedevice"
	"github.com/mortendnk/touchhub/server/internal/store"
)

func TestSoundbarSettingsAndTVMode(t *testing.T) {
	e := newEnv(t)

	st300, err := fakedevice.Start(fakedevice.Config{Model: "ST300", DeviceID: "04A316000300", Name: "Wohnzimmer"})
	if err != nil {
		t.Fatal(err)
	}
	defer st300.Close()

	var tv, kitchen devices.State

	e.must("POST", "/devices", map[string]string{"host": st300.HTTPAddr()}, &tv)
	e.must("POST", "/devices", map[string]string{"host": e.dev1.HTTPAddr()}, &kitchen)

	if tv.Pro == nil || tv.Pro.CECMode != "CEC_MODE_ALTERNATE" || tv.Pro.Bass == nil || len(tv.Pro.AudioModes) != 2 {
		t.Fatalf("pro state = %+v", tv.Pro)
	}

	if kitchen.Pro != nil {
		t.Fatalf("ST20 must not have soundbar settings: %+v", kitchen.Pro)
	}

	id := "/devices/" + tv.DeviceID

	var st devices.State

	delay := 40
	e.must("POST", id+"/audio", api.AudioRequest{AudioMode: "AUDIO_MODE_DIALOG", AVSyncDelay: &delay}, &st)

	if st.Pro.AudioMode != "AUDIO_MODE_DIALOG" || *st.Pro.AVSyncDelay != 40 {
		t.Fatalf("audio = %+v", st.Pro)
	}

	if code := e.do("POST", id+"/audio", map[string]string{"audio_mode": "AUDIO_MODE_LOUD"}, nil); code != http.StatusBadRequest {
		t.Fatalf("unknown audio mode: %d", code)
	}

	bass, treble := 60, -10
	e.must("POST", id+"/tone", api.ToneRequest{Bass: &bass, Treble: &treble}, &st)

	if st.Pro.Bass.Value != 50 || st.Pro.Treble.Value != 0 {
		t.Fatalf("tone should snap to steps of 25: %+v %+v", st.Pro.Bass, st.Pro.Treble)
	}

	center := 34
	e.must("POST", id+"/levels", api.LevelsRequest{Center: &center}, &st)

	if st.Pro.CenterLevel.Value != 30 {
		t.Fatalf("center = %+v", st.Pro.CenterLevel)
	}

	e.must("POST", id+"/cec", map[string]string{"mode": "CEC_MODE_OFF"}, &st)
	e.must("POST", id+"/hdmi", map[string]string{"assignment": "HDMI_IN_BUTTON_NONE"}, &st)

	if st.Pro.CECMode != "CEC_MODE_OFF" {
		t.Fatalf("cec = %q", st.Pro.CECMode)
	}

	if code := e.do("POST", "/devices/"+kitchen.DeviceID+"/cec", map[string]string{"mode": "CEC_MODE_OFF"}, nil); code != http.StatusBadRequest {
		t.Fatalf("CEC on an ST20: %d", code)
	}

	// TV mode: the kitchen plays AUX, the TV speaker is in standby with
	// normal audio mode.
	e.must("POST", id+"/audio", map[string]string{"audio_mode": "AUDIO_MODE_NORMAL"}, nil)
	e.must("POST", "/devices/"+kitchen.DeviceID+"/power", map[string]bool{"on": true}, nil)

	var scene store.Scene

	e.must("POST", "/scenes/tv-mode", map[string]string{}, &scene)

	if scene.Name != "TV-Modus" || len(scene.Actions) != 2 {
		t.Fatalf("scene = %+v", scene)
	}

	var res api.SceneResult

	e.must("POST", "/scenes/"+itoa(scene.ID)+"/run", nil, &res)

	if !res.OK {
		t.Fatalf("run = %+v", res)
	}

	tvState := st300.Snapshot()
	if tvState.Standby || tvState.Playing.Source != "PRODUCT" || tvState.Playing.SourceAccount != "TV" || tvState.DSP.AudioMode != "AUDIO_MODE_DIALOG" {
		t.Fatalf("TV after scene: %+v, dsp %+v", tvState.Playing, tvState.DSP)
	}

	if k := e.dev1.Snapshot(); !k.Standby {
		t.Fatalf("kitchen should be in standby; steps %+v", res.Steps)
	}
}
