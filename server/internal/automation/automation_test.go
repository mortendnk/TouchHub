package automation

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mortendnk/touchhub/server/internal/devices"
	"github.com/mortendnk/touchhub/server/internal/events"
	"github.com/mortendnk/touchhub/server/internal/fakedevice"
	"github.com/mortendnk/touchhub/server/internal/store"
)

func setup(t *testing.T) (*store.Store, *devices.Manager, *fakedevice.Device, string) {
	t.Helper()

	dir := t.TempDir()

	st, err := store.Open(filepath.Join(dir, "touchhub.db"))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = st.Close() })

	dev, err := fakedevice.Start(fakedevice.Config{Model: "ST20", DeviceID: "AAAAAAAAAAA1", Name: "Kitchen"})
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(dev.Close)

	mgr := &devices.Manager{Store: st, Hub: events.NewHub(), DiscoverInterval: -1, NoWebSocket: true}
	if _, err := mgr.Add(context.Background(), dev.HTTPAddr()); err != nil {
		t.Fatal(err)
	}

	return st, mgr, dev, dir
}

func TestAlarmAndSleepTimer(t *testing.T) {
	st, mgr, dev, _ := setup(t)
	runner := &Runner{Devices: mgr, Store: st, PublicURL: "http://hub.test:8000", WakeDelay: time.Millisecond}
	berlin, _ := time.LoadLocation("Europe/Berlin")

	// Monday 2026-11-09 07:02 in Berlin.
	now := time.Date(2026, 11, 9, 7, 2, 0, 0, berlin)
	sched := &Scheduler{Store: st, Runner: runner, Location: berlin, Now: func() time.Time { return now }}

	vol := 15

	if _, err := st.SaveTimer(context.Background(), store.Timer{Kind: "alarm", DeviceID: "AAAAAAAAAAA1", Time: "07:00", Days: []int{1, 2, 3, 4, 5}, Preset: 2, Volume: &vol, Enabled: true}); err != nil {
		t.Fatal(err)
	}

	dev.Update(func(s *fakedevice.State) {
		s.Presets[1] = &fakedevice.Preset{ID: 2, Content: fakedevice.ContentItem{Source: "AUX", SourceAccount: "AUX", ItemName: "Morning"}}
	})

	sched.Tick(context.Background())

	snap := dev.Snapshot()
	if snap.Standby || snap.Playing.ItemName != "Morning" || snap.Volume != 15 {
		t.Fatalf("alarm did not ring: standby=%v playing=%+v volume=%d", snap.Standby, snap.Playing, snap.Volume)
	}

	// It rings once per day.
	dev.Update(func(s *fakedevice.State) { s.Standby = true })
	sched.Tick(context.Background())

	if !dev.Snapshot().Standby {
		t.Fatal("alarm rang twice")
	}

	// Not on Saturday.
	now = time.Date(2026, 11, 14, 7, 1, 0, 0, berlin)
	sched.Tick(context.Background())

	if !dev.Snapshot().Standby {
		t.Fatal("alarm rang on a Saturday")
	}

	// Sleep timer switches off once due and disappears.
	dev.Update(func(s *fakedevice.State) { s.Standby = false })
	_, _ = mgr.RefreshNow(context.Background(), "AAAAAAAAAAA1")

	at := now.Add(10 * time.Minute)
	if _, err := st.SaveTimer(context.Background(), store.Timer{Kind: "sleep", DeviceID: "AAAAAAAAAAA1", At: &at, Enabled: true}); err != nil {
		t.Fatal(err)
	}

	sched.Tick(context.Background())

	if dev.Snapshot().Standby {
		t.Fatal("sleep timer fired early")
	}

	now = now.Add(11 * time.Minute)
	sched.Tick(context.Background())

	if !dev.Snapshot().Standby {
		t.Fatal("sleep timer did not switch off")
	}

	list, _ := st.ListTimers(context.Background())
	if len(list) != 1 || list[0].Kind != "alarm" {
		t.Fatalf("timers after sleep = %+v", list)
	}
}

func TestBackupAndRestore(t *testing.T) {
	st, _, _, dir := setup(t)

	if err := os.MkdirAll(filepath.Join(dir, "backups", "X"), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, "backups", "X", "snap.json"), []byte(`{"a":1}`), 0o640); err != nil {
		t.Fatal(err)
	}

	if err := st.SetSetting(context.Background(), "marker", "before"); err != nil {
		t.Fatal(err)
	}

	b := &Backups{Store: st, DataDir: dir}

	path, err := b.Create(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if len(b.List()) != 1 {
		t.Fatalf("list = %v", b.List())
	}

	restoreDir := t.TempDir()
	if err := Restore(path, restoreDir); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(filepath.Join(restoreDir, "backups", "X", "snap.json"))
	if err != nil || string(got) != `{"a":1}` {
		t.Fatalf("restored file = %q, %v", got, err)
	}

	st2, err := store.Open(filepath.Join(restoreDir, "touchhub.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()

	if v, err := st2.GetSetting(context.Background(), "marker"); err != nil || v != "before" {
		t.Fatalf("restored setting = %q, %v", v, err)
	}
}

func TestGentleAlarm(t *testing.T) {
	st, mgr, dev, _ := setup(t)
	runner := &Runner{Devices: mgr, Store: st, PublicURL: "http://hub.test:8000", WakeDelay: time.Millisecond}
	berlin, _ := time.LoadLocation("Europe/Berlin")

	var now atomic.Pointer[time.Time]

	set := func(t time.Time) { now.Store(&t) }
	set(time.Date(2026, 11, 9, 7, 0, 30, 0, berlin))

	sched := &Scheduler{Store: st, Runner: runner, Location: berlin, Now: func() time.Time { return *now.Load() }, RampStep: 20 * time.Millisecond, Log: slog.Default()}

	vol := 20
	if _, err := st.SaveTimer(context.Background(), store.Timer{Kind: "alarm", DeviceID: "AAAAAAAAAAA1", Time: "07:00", Preset: 1, Volume: &vol, Fade: 1, Enabled: true}); err != nil {
		t.Fatal(err)
	}

	dev.Update(func(s *fakedevice.State) {
		s.Presets[0] = &fakedevice.Preset{ID: 1, Content: fakedevice.ContentItem{Source: "AUX", SourceAccount: "AUX", ItemName: "Morning"}}
	})

	sched.Tick(context.Background())

	if v := dev.Snapshot().Volume; v != fadeFloor {
		t.Fatalf("gentle alarm starts at %d, want %d", v, fadeFloor)
	}

	wait := func(want int) {
		t.Helper()

		for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
			if dev.Snapshot().Volume == want {
				return
			}
		}

		t.Fatalf("volume = %d, want %d", dev.Snapshot().Volume, want)
	}

	set(now.Load().Add(30 * time.Second))
	wait(12) // halfway between 4 and 20

	set(now.Load().Add(time.Minute))
	wait(20)
}
