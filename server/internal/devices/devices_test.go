package devices

import (
	"context"
	"net"
	"strconv"
	"testing"

	"github.com/gesellix/bose-soundtouch/pkg/models"

	"github.com/mortendnk/touchhub/server/internal/fakedevice"
)

func TestClassifyMarge(t *testing.T) {
	own := []string{"http://192.168.178.10:8000", "http://touchhub.local:8000"}

	tests := []struct {
		url  string
		want MargeState
	}{
		{"", MargeNone},
		{"garbage", MargeNone},
		{"https://streaming.bose.com", MargeBose},
		{"https://streaming.bose.com/marge", MargeBose},
		{"http://no-marge.com", MargeForeign},
		{"http://soundploy.gmuth.de/marge", MargeForeign},
		{"http://192.168.178.10:8000/marge", MargeTouchHub},
		{"http://touchhub.local:8000/marge", MargeTouchHub},
		{"http://192.168.178.10:9000/marge", MargeForeign},
	}

	for _, tt := range tests {
		if got := ClassifyMarge(tt.url, own...); got != tt.want {
			t.Errorf("ClassifyMarge(%q) = %s, want %s", tt.url, got, tt.want)
		}
	}
}

func TestFirmwareAtLeast(t *testing.T) {
	tests := []struct {
		v    string
		want bool
	}{
		{"27.0.6.46330.5043500 epdbuild.trunk", true},
		{"27.0.7", true},
		{"28.0.0", true},
		{"27.0.5.1234", false},
		{"22.1.5", false},
		{"", false},
		{"garbage", false},
	}

	for _, tt := range tests {
		if got := FirmwareAtLeast(tt.v, MinFirmware); got != tt.want {
			t.Errorf("FirmwareAtLeast(%q) = %v", tt.v, got)
		}
	}
}

func TestParseEndpoint(t *testing.T) {
	tests := []struct {
		in       string
		host     string
		port     int
		hasError bool
	}{
		{"192.168.178.88", "192.168.178.88", 8090, false},
		{"192.168.178.88:9000", "192.168.178.88", 9000, false},
		{"http://192.168.178.88:8090/", "192.168.178.88", 8090, false},
		{"box.local", "box.local", 8090, false},
		{"", "", 0, true},
		{"1.2.3.4:x", "", 0, true},
	}

	for _, tt := range tests {
		ep, err := ParseEndpoint(tt.in)
		if (err != nil) != tt.hasError {
			t.Errorf("ParseEndpoint(%q) err = %v", tt.in, err)
			continue
		}

		if !tt.hasError && (ep.Host != tt.host || ep.HTTPPort != tt.port) {
			t.Errorf("ParseEndpoint(%q) = %+v", tt.in, ep)
		}
	}
}

func TestProfileForUnknownDeviceIsGeneric(t *testing.T) {
	p := ProfileFor(&models.DeviceInfo{Type: "Mystery Box 9000"}, nil, nil)
	if p.Key != "generic" || !p.Has(FeatureVolume) || !p.Has(FeatureBass) {
		t.Errorf("profile = %+v", p)
	}

	if p := ProfileFor(nil, nil, nil); p.Key != "generic" {
		t.Errorf("nil profile = %+v", p)
	}
}

func fakeEndpoint(t *testing.T, d *fakedevice.Device) Endpoint {
	t.Helper()

	ep, err := ParseEndpoint(d.HTTPAddr())
	if err != nil {
		t.Fatal(err)
	}

	port := func(addr string) int {
		if addr == "" {
			return freePort(t) // nothing listens there
		}

		_, p, _ := net.SplitHostPort(addr)
		n, _ := strconv.Atoi(p)

		return n
	}

	ep.TelnetPort = port(d.TelnetAddr())
	ep.SSHPort = port(d.SSHAddr())

	return ep
}

func freePort(t *testing.T) int {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	p := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	return p
}

func startFake(t *testing.T, cfg fakedevice.Config) *fakedevice.Device {
	t.Helper()

	d, err := fakedevice.Start(cfg)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(d.Close)

	return d
}

func TestInspectMigratedST20WithForeignPresets(t *testing.T) {
	d := startFake(t, fakedevice.Config{
		Model:     "ST20",
		DeviceID:  "F45EAB000020",
		Name:      "SoundTouch Esszimmer",
		SSHListen: "127.0.0.1:0",
		URLs:      fakedevice.CloudURLs{Marge: "http://no-marge.com", BMX: "http://no-marge.com", SwUpdate: "http://no-marge.com", Stats: "http://no-marge.com"},
	})

	// Preset copied verbatim from the real ST20 (testdata/st20-real/presets.xml).
	d.Update(func(s *fakedevice.State) {
		s.Presets[0] = &fakedevice.Preset{ID: 1, Content: fakedevice.ContentItem{
			Source: "LOCAL_INTERNET_RADIO", Type: "stationurl", ItemName: "orion station", IsPresetable: true,
			Location: "http://soundploy.gmuth.de/v2/orion/station?data=eyJuYW1lIjoiUmFkaW8gQk9CISIsInN0cmVhbVVybCI6Imh0dHBzOi8vc3RyZWFtcy5yYWRpb2JvYi5kZS9ib2ItbGl2ZS9tcDMtMTkyLyIsImltYWdlVXJsIjoiIn0=",
		}}
	})

	r, err := Inspect(context.Background(), fakeEndpoint(t, d), InspectOptions{})
	if err != nil {
		t.Fatal(err)
	}

	if r.DeviceID != "F45EAB000020" || r.Type != "SoundTouch 20" || r.Profile.Key != "st20" {
		t.Errorf("identity = %+v", r)
	}

	if r.MargeState != MargeForeign || !r.FirmwareOK || !r.Telnet || !r.SSH {
		t.Errorf("state: marge=%s fw=%v telnet=%v ssh=%v", r.MargeState, r.FirmwareOK, r.Telnet, r.SSH)
	}

	if len(r.Presets) != 1 || r.Presets[0].Name != "Radio BOB!" || r.Presets[0].Station == nil ||
		r.Presets[0].Station.StreamURL != "https://streams.radiobob.de/bob-live/mp3-192/" {
		t.Errorf("presets = %+v", r.Presets)
	}

	if !r.Profile.Has(FeatureBluetooth) || r.Profile.Has(FeatureTV) || r.Bass == nil {
		t.Errorf("profile = %+v", r.Profile)
	}

	if len(r.Errors) != 0 {
		t.Errorf("errors = %v", r.Errors)
	}
}

func TestInspectST300AndST30(t *testing.T) {
	st300 := startFake(t, fakedevice.Config{Model: "ST300", Telnet: fakedevice.TelnetClosed})

	r, err := Inspect(context.Background(), fakeEndpoint(t, st300), InspectOptions{})
	if err != nil {
		t.Fatal(err)
	}

	for _, f := range []Feature{FeatureTV, FeatureDSP, FeatureCEC, FeatureHDMI, FeatureToneControl} {
		if !r.Profile.Has(f) {
			t.Errorf("ST300 missing %s", f)
		}
	}

	if r.Profile.Has(FeatureBass) || r.Telnet || r.MargeState != MargeBose {
		t.Errorf("ST300 report = %+v", r)
	}

	st30 := startFake(t, fakedevice.Config{Model: "ST30", Firmware: "22.1.5.31234.1234567 epdbuild"})

	r, err = Inspect(context.Background(), fakeEndpoint(t, st30), InspectOptions{SkipPorts: true})
	if err != nil {
		t.Fatal(err)
	}

	if r.FirmwareOK || r.Profile.Key != "st30" || r.Profile.Has(FeatureBluetooth) {
		t.Errorf("ST30 report: fw=%v profile=%+v", r.FirmwareOK, r.Profile)
	}
}

func TestInspectUnreachable(t *testing.T) {
	ep := NewEndpoint("127.0.0.1")
	ep.HTTPPort = freePort(t)

	if _, err := Inspect(context.Background(), ep, InspectOptions{SkipPorts: true}); err == nil {
		t.Fatal("expected error")
	}
}

func TestDiscoverManualHostsDedupes(t *testing.T) {
	a := startFake(t, fakedevice.Config{Model: "ST20", Name: "B Kitchen"})
	b := startFake(t, fakedevice.Config{Model: "ST300", Name: "A Living"})

	found, errs := Discover(context.Background(), DiscoverOptions{
		Hosts: []string{a.HTTPAddr(), b.HTTPAddr(), a.HTTPAddr(), "127.0.0.1:" + strconv.Itoa(freePort(t)), ""},
	})

	if len(errs) != 1 { // the empty host
		t.Errorf("errs = %v", errs)
	}

	if len(found) != 2 {
		t.Fatalf("found = %+v", found)
	}

	if found[0].Name != "A Living" || found[1].DeviceID != a.DeviceID() || found[0].Methods[0] != "manual" {
		t.Errorf("found = %+v", found)
	}
}
