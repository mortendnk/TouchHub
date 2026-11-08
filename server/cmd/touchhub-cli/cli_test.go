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

	"github.com/mortendnk/touchhub/server/internal/api"
	"github.com/mortendnk/touchhub/server/internal/app"
	"github.com/mortendnk/touchhub/server/internal/config"
	"github.com/mortendnk/touchhub/server/internal/devices"
	"github.com/mortendnk/touchhub/server/internal/fakedevice"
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
	a.Engine.PairSettle = 10 * time.Millisecond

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

func TestControlCommandsViaAPI(t *testing.T) {
	d := startFake(t, fakedevice.Config{Model: "ST20", Name: "Esszimmer"})

	dir, err := os.MkdirTemp("", "touchhub-cli")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	cfg := config.Default()
	cfg.DataDir = dir
	cfg.PublicURL = "http://192.168.178.10:8000"

	a, err := app.New(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()

	key, err := api.EnsureAPIKey(context.Background(), a.Store)
	if err != nil {
		t.Fatal(err)
	}

	hub := httptest.NewServer(a.Router())
	defer hub.Close()

	flags := []string{"--api", hub.URL, "--api-key", key}
	cmd := func(args ...string) string {
		t.Helper()

		// Flags of a subcommand follow its name; arguments come last.
		n := 1
		if args[0] == "preset" || args[0] == "station" || args[0] == "devices" || args[0] == "group" || args[0] == "system" {
			n = 2
		}

		all := append(append(append([]string{}, args[:n]...), flags...), args[n:]...)

		return run(t, all...)
	}

	if out := cmd("devices", "add", d.HTTPAddr()); !strings.Contains(out, "Esszimmer") {
		t.Fatalf("devices add:\n%s", out)
	}

	if out := cmd("volume", "esszimmer", "42"); !strings.Contains(out, "volume 42") {
		t.Fatalf("volume:\n%s", out)
	}

	var st api.StationView
	if err := json.Unmarshal([]byte(cmd("station", "add", "--json", "--name", "Test FM", "http://example.invalid/test")), &st); err != nil || st.ID == "" {
		t.Fatalf("station add: %v %+v", err, st)
	}

	cmd("preset", "set", "Esszimmer", "3", st.ID)

	if out := cmd("preset", "list", "Esszimmer"); !strings.Contains(out, "Test FM") || !strings.Contains(out, st.ID) {
		t.Fatalf("preset list:\n%s", out)
	}

	if out := cmd("power", "Esszimmer", "off"); !strings.Contains(out, "standby") {
		t.Fatalf("power off:\n%s", out)
	}

	if out := cmd("system", "health"); !strings.Contains(out, "1/1 devices online") {
		t.Fatalf("health:\n%s", out)
	}
}
