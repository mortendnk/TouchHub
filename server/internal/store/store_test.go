package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func open(t *testing.T) *Store {
	t.Helper()

	s, err := Open(filepath.Join(t.TempDir(), "touchhub.db"))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = s.Close() })

	return s
}

func TestReopenKeepsSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db.sqlite")

	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}

	if err := s.SetSetting(context.Background(), "k", "v"); err != nil {
		t.Fatal(err)
	}

	_ = s.Close()

	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	if v, err := s.GetSetting(context.Background(), "k"); err != nil || v != "v" {
		t.Fatalf("setting = %q, %v", v, err)
	}
}

func TestDevicesBackupsRuns(t *testing.T) {
	s := open(t)
	ctx := context.Background()

	if _, err := s.GetDevice(ctx, "X"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v", err)
	}

	d := Device{DeviceID: "F45EAB000020", Name: "Esszimmer", Host: "192.168.178.88", HTTPPort: 8090, LastSeen: time.Now()}
	if err := s.UpsertDevice(ctx, d); err != nil {
		t.Fatal(err)
	}

	d.Host = "192.168.178.99"
	if err := s.UpsertDevice(ctx, d); err != nil {
		t.Fatal(err)
	}

	got, err := s.GetDevice(ctx, d.DeviceID)
	if err != nil || got.Host != "192.168.178.99" {
		t.Fatalf("device = %+v, %v", got, err)
	}

	bid, err := s.AddBackup(ctx, Backup{DeviceID: d.DeviceID, Reason: "pre-migration", Snapshot: `{"a":1}`})
	if err != nil {
		t.Fatal(err)
	}

	rid, err := s.StartRun(ctx, d.DeviceID, "migrate")
	if err != nil {
		t.Fatal(err)
	}

	if err := s.FinishRun(ctx, rid, "telnet", "succeeded", bid, "log", `{}`); err != nil {
		t.Fatal(err)
	}

	run, err := s.GetRun(ctx, rid)
	if err != nil || run.Status != "succeeded" || run.BackupID.Int64 != bid || !run.FinishedAt.Valid {
		t.Fatalf("run = %+v, %v", run, err)
	}

	backups, err := s.ListBackups(ctx, d.DeviceID)
	if err != nil || len(backups) != 1 {
		t.Fatalf("backups = %+v, %v", backups, err)
	}
}

func TestStations(t *testing.T) {
	s := open(t)
	ctx := context.Background()

	st, err := s.UpsertStation(ctx, Station{Name: "Radio BOB!", StreamURL: "https://streams.radiobob.de/bob-live/mp3-192/"})
	if err != nil || st.ID == "" || st.HLS {
		t.Fatalf("station = %+v, %v", st, err)
	}

	hls, err := s.UpsertStation(ctx, Station{Name: "HLS", StreamURL: "https://x/live/master.m3u8?token=1"})
	if err != nil || !hls.HLS {
		t.Fatalf("hls = %+v, %v", hls, err)
	}

	if err := s.SetFavorite(ctx, st.ID, true); err != nil {
		t.Fatal(err)
	}

	// Re-import must keep the favorite flag and the ID.
	again, err := s.UpsertStation(ctx, Station{Name: "Radio BOB", StreamURL: st.StreamURL})
	if err != nil || again.ID != st.ID || !again.Favorite || again.Name != "Radio BOB" {
		t.Fatalf("again = %+v, %v", again, err)
	}

	favs, err := s.ListStations(ctx, true)
	if err != nil || len(favs) != 1 {
		t.Fatalf("favs = %+v, %v", favs, err)
	}

	if err := s.SetFavorite(ctx, "missing", true); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v", err)
	}

	if err := s.IncCounter(ctx, "stats.usage"); err != nil {
		t.Fatal(err)
	}

	if c, _ := s.Counters(ctx); c["stats.usage"] != 1 {
		t.Fatalf("counters = %v", c)
	}
}
