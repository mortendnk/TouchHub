package migrate

import (
	"context"
	"net"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mortendnk/touchhub/server/internal/devices"
	"github.com/mortendnk/touchhub/server/internal/fakedevice"
	"github.com/mortendnk/touchhub/server/internal/store"
)

const hubBase = "http://192.168.178.10:8000"

// Preset 1 of the real ST20 (testdata/st20-real/presets.xml).
const soundployBOB = "http://soundploy.gmuth.de/v2/orion/station?data=eyJuYW1lIjoiUmFkaW8gQk9CISIsInN0cmVhbVVybCI6Imh0dHBzOi8vc3RyZWFtcy5yYWRpb2JvYi5kZS9ib2ItbGl2ZS9tcDMtMTkyLyIsImltYWdlVXJsIjoiIn0="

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

func port(addr string) int {
	_, p, _ := net.SplitHostPort(addr)
	n, _ := strconv.Atoi(p)

	return n
}

type fixture struct {
	dev *fakedevice.Device
	ep  devices.Endpoint
	eng *Engine
	st  *store.Store
}

// newFixture starts a fake device. telnetPort/sshPort of the endpoint are
// fixed up front so they stay valid when the fake toggles listeners.
func newFixture(t *testing.T, cfg fakedevice.Config) *fixture {
	t.Helper()

	if cfg.SSHListen == "open" {
		cfg.SSHListen = "127.0.0.1:" + strconv.Itoa(freePort(t))
	}

	sshPort := freePort(t)
	if cfg.SSHListen != "" {
		sshPort = port(cfg.SSHListen)
	}

	dev, err := fakedevice.Start(cfg)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(dev.Close)

	ep, _ := devices.ParseEndpoint(dev.HTTPAddr())
	ep.SSHPort = sshPort
	ep.TelnetPort = freePort(t)

	if dev.TelnetAddr() != "" {
		ep.TelnetPort = port(dev.TelnetAddr())
	}

	dir := t.TempDir()

	st, err := store.Open(filepath.Join(dir, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = st.Close() })

	eng := &Engine{
		Store: st, BaseURL: hubBase, BackupDir: filepath.Join(dir, "backups"),
		RebootGrace: 300 * time.Millisecond, PollInterval: 20 * time.Millisecond, RebootTimeout: 5 * time.Second, PairSettle: 10 * time.Millisecond,
		ProbeTimeout: 500 * time.Millisecond, PlayTimeout: 2 * time.Second,
	}

	return &fixture{dev: dev, ep: ep, eng: eng, st: st}
}

func foreignST20() fakedevice.Config {
	return fakedevice.Config{
		Model: "ST20", DeviceID: "F45EAB000020", Name: "SoundTouch Esszimmer",
		URLs: fakedevice.CloudURLs{Marge: "http://no-marge.com", BMX: "http://no-marge.com/bmx", SwUpdate: "http://no-marge.com/upd", Stats: "http://no-marge.com"},
	}
}

func withForeignPreset(d *fakedevice.Device) {
	d.Update(func(s *fakedevice.State) {
		s.Presets[0] = &fakedevice.Preset{ID: 1, Content: fakedevice.ContentItem{
			Source: "LOCAL_INTERNET_RADIO", Type: "stationurl", ItemName: "orion station", Location: soundployBOB, IsPresetable: true,
		}}
	})
}

func requireSuccess(t *testing.T, res *Result, err error, method Method) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}

	if res.Status != StatusSucceeded || res.Method != method {
		t.Fatalf("status=%s method=%s error=%s axes=%+v\nlog:\n%s", res.Status, res.Method, res.Error, res.Axes, res.Log)
	}
}

func TestMigrateViaTelnet(t *testing.T) {
	f := newFixture(t, foreignST20())
	withForeignPreset(f.dev)

	res, err := f.eng.Migrate(context.Background(), f.ep, DefaultMigrateOptions())
	requireSuccess(t, res, err, MethodTelnet)

	s := f.dev.Snapshot()
	if s.Runtime.Marge != hubBase || s.EnvLayer == nil || s.EnvLayer.BMX != hubBase+"/bmx/registry/v1/services" || s.Reboots != 1 {
		t.Errorf("device state: runtime=%+v env=%+v reboots=%d", s.Runtime, s.EnvLayer, s.Reboots)
	}

	if s.AccountUUID == "" {
		t.Error("pairing did not set an account")
	}

	p := s.Presets[0]
	if p == nil || !strings.HasPrefix(p.Content.Location, hubBase+"/core02/svc-bmx-adapter-orion/prod/orion/station?data=") || p.Content.ItemName != "Radio BOB!" {
		t.Errorf("preset 1 not re-pointed: %+v", p)
	}

	if !s.Standby {
		t.Error("radio check must return the device to standby")
	}

	if res.Imported != 1 || res.BackupID == 0 {
		t.Errorf("imported=%d backup=%d", res.Imported, res.BackupID)
	}

	stations, _ := f.st.ListStations(context.Background(), false)
	if len(stations) != 1 || stations[0].StreamURL != "https://streams.radiobob.de/bob-live/mp3-192/" {
		t.Errorf("stations = %+v", stations)
	}

	// Second run is idempotent: no further reboot.
	res, err = f.eng.Migrate(context.Background(), f.ep, DefaultMigrateOptions())
	requireSuccess(t, res, err, MethodTelnet)

	if f.dev.Snapshot().Reboots != 1 || !strings.Contains(res.Log, "already point at TouchHub") {
		t.Errorf("second run rebooted again or did not detect migration:\n%s", res.Log)
	}
}

func TestMigrateViaSSH(t *testing.T) {
	cfg := fakedevice.Config{Model: "ST30", Telnet: fakedevice.TelnetClosed, SSHListen: "open"}
	f := newFixture(t, cfg)

	res, err := f.eng.Migrate(context.Background(), f.ep, MigrateOptions{})
	requireSuccess(t, res, err, MethodSSH)

	s := f.dev.Snapshot()
	if s.Runtime.Marge != hubBase {
		t.Errorf("runtime = %+v", s.Runtime)
	}

	if !strings.Contains(s.Files[PrivateCfgPath+".original"], "streaming.bose.com") {
		t.Error("original config not preserved")
	}

	if !strings.Contains(s.Files[PrivateCfgPath], "<usePandoraProductionServer>true</usePandoraProductionServer>") {
		t.Error("other config fields must be preserved")
	}

	if _, persisted := s.Files[RemoteServicesPath]; persisted {
		t.Error("remote_services must not be persisted by default")
	}
}

func TestMigrateTelnetUnsupportedFallsBackToSSH(t *testing.T) {
	f := newFixture(t, fakedevice.Config{Telnet: fakedevice.TelnetUnsupported, SSHListen: "open"})

	res, err := f.eng.Migrate(context.Background(), f.ep, MigrateOptions{})
	requireSuccess(t, res, err, MethodSSH)

	if len(res.Scan.Notes) == 0 {
		t.Error("expected a note about the rejected telnet commands")
	}
}

func TestMigrateViaUSB(t *testing.T) {
	f := newFixture(t, fakedevice.Config{Model: "ST300", Telnet: fakedevice.TelnetClosed})

	res, err := f.eng.Migrate(context.Background(), f.ep, MigrateOptions{})
	if err != nil || res.Status != StatusNeedsUSB || len(res.Next) == 0 {
		t.Fatalf("res = %+v, %v", res, err)
	}

	if f.dev.Snapshot().Runtime != fakedevice.BoseURLs {
		t.Fatal("nothing may be written before the stick is in")
	}

	// User follows the steps: stick in, power cycle.
	f.dev.InsertUSBStick("127.0.0.1:" + strconv.Itoa(f.ep.SSHPort))
	f.dev.Reboot()

	res, err = f.eng.Migrate(context.Background(), f.ep, MigrateOptions{})
	requireSuccess(t, res, err, MethodSSH)

	if !strings.Contains(strings.Join(res.Next, " "), "remove it") {
		t.Errorf("expected stick removal hint: %v", res.Next)
	}

	// Stick removed: SSH closes, the migration stays.
	f.dev.RemoveUSBStick()
	f.dev.Reboot()

	if f.dev.SSHAddr() != "" || f.dev.Snapshot().Runtime.Marge != hubBase {
		t.Errorf("after stick removal ssh=%q runtime=%+v", f.dev.SSHAddr(), f.dev.Snapshot().Runtime)
	}
}

func TestOldFirmwareStops(t *testing.T) {
	f := newFixture(t, fakedevice.Config{Model: "ST30", Firmware: "22.1.5.31234.1234567 epdbuild"})

	res, err := f.eng.Migrate(context.Background(), f.ep, MigrateOptions{})
	if err != nil || res.Status != StatusFirmwareTooOld {
		t.Fatalf("res = %+v, %v", res, err)
	}

	if f.dev.Snapshot().Reboots != 0 || f.dev.Snapshot().Runtime != fakedevice.BoseURLs {
		t.Fatal("device was changed")
	}
}

func TestRevertToBoseAndToBackup(t *testing.T) {
	f := newFixture(t, foreignST20())
	withForeignPreset(f.dev)
	ctx := context.Background()

	res, err := f.eng.Migrate(ctx, f.ep, DefaultMigrateOptions())
	requireSuccess(t, res, err, MethodTelnet)

	res, err = f.eng.Revert(ctx, f.ep, RevertOptions{Target: "backup", RestorePresets: true})
	requireSuccess(t, res, err, MethodTelnet)

	s := f.dev.Snapshot()
	if s.Runtime.Marge != "http://no-marge.com" || s.Presets[0] == nil || s.Presets[0].Content.Location != soundployBOB {
		t.Fatalf("after revert to backup: runtime=%+v preset=%+v", s.Runtime, s.Presets[0])
	}

	res, err = f.eng.Revert(ctx, f.ep, RevertOptions{Target: "bose"})
	requireSuccess(t, res, err, MethodTelnet)

	if got := f.dev.Snapshot().Runtime; got != fakedevice.BoseURLs {
		t.Fatalf("after revert to bose: %+v", got)
	}
}

func TestRewriteCfg(t *testing.T) {
	in := fakedevice.RenderPrivateCfg(fakedevice.BoseURLs)
	target := URLs{Marge: "http://h:1", BMX: "http://h:1/b", SwUpdate: "http://h:1/u", Stats: "http://h:1"}

	out, err := RewriteCfg(in, target)
	if err != nil {
		t.Fatal(err)
	}

	if got, ok := ParseCfg(out); !ok || got != target {
		t.Fatalf("parsed = %+v", got)
	}

	if _, err := RewriteCfg("<SoundTouchSdkPrivateCfg/>", target); err == nil {
		t.Fatal("missing elements must fail")
	}

	if _, err := RewriteCfg(in, URLs{Marge: "http://a b", BMX: "x", SwUpdate: "x", Stats: "x"}); err == nil {
		t.Fatal("invalid URL must fail")
	}
}

// The real ST300 kept the Bose account ID through the reboot, then dropped
// it and had no internet radio source. Migration must pair with TouchHub's
// own account whenever the device reports any other ID.
func TestMigrateReplacesForeignAccount(t *testing.T) {
	f := newFixture(t, fakedevice.Config{Model: "ST300", DeviceID: "04A316000300"})
	f.dev.Update(func(s *fakedevice.State) { s.AccountUUID = "1000001" })

	res, err := f.eng.Migrate(context.Background(), f.ep, MigrateOptions{ImportPresets: true})
	requireSuccess(t, res, err, MethodTelnet)

	own, err := f.eng.accountID(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if got := f.dev.Snapshot().AccountUUID; got != own {
		t.Fatalf("device account = %q, want TouchHub's %q", got, own)
	}
}

// After pairing, the real ST300 loaded an empty preset list from the new
// account. RestorePresets brings the presets of the pre-migration backup
// back, with radio pointing at TouchHub.
func TestRestorePresetsFromBackup(t *testing.T) {
	f := newFixture(t, foreignST20())
	withForeignPreset(f.dev)

	res, err := f.eng.Migrate(context.Background(), f.ep, MigrateOptions{ImportPresets: true})
	requireSuccess(t, res, err, MethodTelnet)

	f.dev.Update(func(s *fakedevice.State) {
		for i := range s.Presets {
			s.Presets[i] = nil
		}
	})

	out, err := f.eng.RestorePresets(context.Background(), f.ep, 0, false)
	if err != nil {
		t.Fatal(err)
	}

	if out.BackupID != res.BackupID || len(out.Axes) != 1 || !out.Axes[0].OK {
		t.Fatalf("restore = %+v", out)
	}

	p := f.dev.Snapshot().Presets[0]
	if p == nil || !strings.HasPrefix(p.Content.Location, hubBase+"/core02/") {
		t.Fatalf("preset 1 = %+v", p)
	}

	// A second run keeps what is there.
	out, err = f.eng.RestorePresets(context.Background(), f.ep, 0, false)
	if err != nil || !strings.Contains(out.Axes[0].Detail, "kept") {
		t.Fatalf("second restore = %+v, %v", out, err)
	}
}
