package safety

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/mortendnk/touchhub/server/internal/store"
)

func at(h, m int) func() time.Time {
	return func() time.Time { return time.Date(2026, 11, 8, h, m, 0, 0, time.UTC) }
}

func TestQuietHoursWindow(t *testing.T) {
	q := QuietHours{Enabled: true, Start: "22:00", End: "07:00", MaxVolume: 15}

	for _, c := range []struct {
		h, m int
		want bool
	}{{21, 59, false}, {22, 0, true}, {3, 0, true}, {6, 59, true}, {7, 0, false}, {12, 0, false}} {
		if got := q.Active(time.Date(2026, 1, 1, c.h, c.m, 0, 0, time.UTC)); got != c.want {
			t.Errorf("%02d:%02d active=%v, want %v", c.h, c.m, got, c.want)
		}
	}

	day := QuietHours{Enabled: true, Start: "13:00", End: "15:00"}
	if !day.Active(time.Date(2026, 1, 1, 14, 0, 0, 0, time.UTC)) || day.Active(time.Date(2026, 1, 1, 16, 0, 0, 0, time.UTC)) {
		t.Error("window within one day")
	}

	if (QuietHours{Start: "22:00", End: "07:00"}).Active(time.Date(2026, 1, 1, 23, 0, 0, 0, time.UTC)) {
		t.Error("disabled window must not be active")
	}
}

func TestLimit(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	ctx := context.Background()
	g := &Guard{Store: st, Location: time.UTC, MaxVolume: 80, MaxVolumeStep: 20, Now: at(12, 0)}
	cur := 10

	if v := g.Limit(ctx, "d", &cur, 90); v != 30 {
		t.Errorf("step limit: %d", v)
	}

	if v := g.Limit(ctx, "d", nil, 90); v != 80 {
		t.Errorf("max: %d", v)
	}

	// Default quiet hours (22-7, max 20) apply at night.
	g.Now = at(23, 30)
	if v := g.Limit(ctx, "d", &cur, 25); v != 20 {
		t.Errorf("quiet hours default: %d", v)
	}

	if err := g.SetQuietHours(ctx, QuietHours{Enabled: true, Start: "21:00", End: "06:00", MaxVolume: 12, Enforce: true}); err != nil {
		t.Fatal(err)
	}

	// A fresh guard reads the stored setting.
	g2 := &Guard{Store: st, Location: time.UTC, Now: at(5, 0)}
	if v := g2.Limit(ctx, "d", nil, 40); v != 12 {
		t.Errorf("stored quiet hours: %d", v)
	}

	if v, ok := g2.Enforced(ctx, 30); !ok || v != 12 {
		t.Errorf("enforce: %d %v", v, ok)
	}

	if _, ok := g2.Enforced(ctx, 10); ok {
		t.Error("below the limit nothing is enforced")
	}

	if err := g.SetQuietHours(ctx, QuietHours{Start: "25:00", End: "06:00"}); err == nil {
		t.Error("bad start accepted")
	}
}
