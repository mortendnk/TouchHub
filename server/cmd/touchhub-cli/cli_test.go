package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mdegn/touchhub/server/internal/api"
	"github.com/mdegn/touchhub/server/internal/app"
	"github.com/mdegn/touchhub/server/internal/config"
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

func TestRemoteMigrateViaAPI(t *testing.T) {
	d := startFake(t, fakedevice.Config{Model: "ST20", URLs: fakedevice.CloudURLs{
		Marge: "http://no-marge.com", BMX: "http://no-marge.com", SwUpdate: "http://no-marge.com", Stats: "http://no-marge.com",
	}})

	cfg := config.Default()
	// Upstream datastore keeps handles open on Windows; clean up best effort.
	dir, err := os.MkdirTemp("", "touchhub-cli")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	cfg.DataDir = dir
	cfg.PublicURL = "http://192.168.178.10:8000"

	a, err := app.New(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()

	a.Engine.RebootGrace = 300 * time.Millisecond
	a.Engine.PollInterval = 20 * time.Millisecond

	key, err := api.EnsureAPIKey(context.Background(), a.Store)
	if err != nil {
		t.Fatal(err)
	}

	hub := httptest.NewServer(a.Router())
	defer hub.Close()

	_, telnetPort, _ := net.SplitHostPort(d.TelnetAddr())

	var out bytes.Buffer

	app := newApp(&out)
	app.ErrWriter = &out

	err = app.Run([]string{"touchhub-cli", "migrate", "scan", "--api", hub.URL, "--api-key", "wrong", d.HTTPAddr()})
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("wrong key must be rejected: %v", err)
	}

	out.Reset()

	err = app.Run([]string{"touchhub-cli", "migrate", "start", "--api", hub.URL, "--api-key", key, "--telnet-port", telnetPort,
		"--no-play", "--yes", d.HTTPAddr()})
	if err != nil {
		t.Fatalf("remote migrate: %v\n%s", err, out.String())
	}

	if !strings.Contains(out.String(), "Status: succeeded") || d.Snapshot().Runtime.Marge != cfg.PublicURL {
		t.Fatalf("output:\n%s\nruntime=%+v", out.String(), d.Snapshot().Runtime)
	}
}
