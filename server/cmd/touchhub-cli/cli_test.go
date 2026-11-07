package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/mdegn/touchhub/server/internal/devices"
	"github.com/mdegn/touchhub/server/internal/fakedevice"
)

func run(t *testing.T, args ...string) string {
	t.Helper()

	var out bytes.Buffer

	app := newApp(&out)
	app.ErrWriter = &out

	if err := app.Run(append([]string{"touchhub-cli"}, args...)); err != nil {
		t.Fatalf("run %v: %v\n%s", args, err, out.String())
	}

	return out.String()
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

func TestDeviceInfoAgainstFakeBox(t *testing.T) {
	d := startFake(t, fakedevice.Config{Model: "ST20", Name: "Esszimmer"})

	out := run(t, "device", "info", "--no-port-probe", d.HTTPAddr())

	for _, want := range []string{"Esszimmer", "SoundTouch 20", d.DeviceID(), "profile st20", "[bose]", "AUX", "(none)"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}

	var r devices.Report
	if err := json.Unmarshal([]byte(run(t, "device", "info", "--json", "--no-port-probe", d.HTTPAddr())), &r); err != nil {
		t.Fatal(err)
	}

	if r.DeviceID != d.DeviceID() || r.Profile.Key != "st20" {
		t.Errorf("json report = %+v", r)
	}
}

func TestDiscoverManualHost(t *testing.T) {
	d := startFake(t, fakedevice.Config{Model: "ST300", Name: "Wohnzimmer"})

	out := run(t, "discover", "--no-ssdp", "--no-mdns", "--host", d.HTTPAddr())
	if !strings.Contains(out, "Wohnzimmer") || !strings.Contains(out, "SoundTouch 300") || !strings.Contains(out, "manual") {
		t.Errorf("discover output:\n%s", out)
	}

	out = run(t, "discover", "--no-ssdp", "--no-mdns")
	if !strings.Contains(out, "No devices found") {
		t.Errorf("empty discover output:\n%s", out)
	}
}
