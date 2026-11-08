package cloudemu

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mortendnk/touchhub/server/internal/store"
)

func newEmu(t *testing.T) (*Emulator, *store.Store, *httptest.Server) {
	t.Helper()

	// The upstream datastore keeps handles open on Windows, so t.TempDir's
	// strict cleanup would fail; remove best-effort instead.
	dir, err := os.MkdirTemp("", "cloudemu")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	st, err := store.Open(filepath.Join(dir, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = st.Close() })

	ts := httptest.NewUnstartedServer(nil)
	base := "http://" + ts.Listener.Addr().String()

	e, err := New(Options{PublicURL: base, DataDir: dir, FirmwareDir: filepath.Join(dir, "fw"), Store: st})
	if err != nil {
		t.Fatal(err)
	}

	ts.Config.Handler = e.Handler()
	ts.Start()
	t.Cleanup(ts.Close)

	return e, st, ts
}

func get(t *testing.T, url string) (int, string) {
	t.Helper()

	resp, err := http.Get(url) //nolint:gosec,noctx // test URL
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	b, _ := io.ReadAll(resp.Body)

	return resp.StatusCode, string(b)
}

func TestURLsFor(t *testing.T) {
	u := URLsFor("http://192.168.178.10:8000/")
	if u.Marge != "http://192.168.178.10:8000" || u.BMX != "http://192.168.178.10:8000/bmx/registry/v1/services" ||
		u.SwUpdate != "http://192.168.178.10:8000/updates/soundtouch" || u.Stats != "http://192.168.178.10:8000" {
		t.Errorf("URLsFor = %+v", u)
	}
}

func TestSpeakerFacingRoutes(t *testing.T) {
	_, st, ts := newEmu(t)

	if code, body := get(t, ts.URL+"/streaming/sourceproviders"); code != 200 || !strings.Contains(body, "LOCAL_INTERNET_RADIO") {
		t.Errorf("sourceproviders = %d %s", code, body)
	}

	code, body := get(t, ts.URL+"/bmx/registry/v1/services")
	if code != 200 || !strings.Contains(body, ts.URL) {
		t.Errorf("bmx registry must point at us: %d %.300s", code, body)
	}

	data := base64.StdEncoding.EncodeToString([]byte(`{"name":"Test FM","streamUrl":"http://hub/stream/abc","imageUrl":""}`))

	code, body = get(t, ts.URL+"/core02/svc-bmx-adapter-orion/prod/orion/station?data="+data)
	if code != 200 || !strings.Contains(body, "http://hub/stream/abc") {
		t.Errorf("orion station = %d %s", code, body)
	}

	if code, _ := get(t, ts.URL+"/streaming/account/1000001/full"); code >= 500 {
		t.Errorf("account full = %d", code)
	}

	resp, err := http.Post(ts.URL+"/streaming/stats/usage", "application/xml", strings.NewReader("<usage/>")) //nolint:noctx
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()

	if c, _ := st.Counters(context.Background()); c["stats.usage"] != 1 {
		t.Errorf("counters = %v", c)
	}
}

func TestSWUpdateDefaultsToNothing(t *testing.T) {
	_, _, ts := newEmu(t)

	code, body := get(t, ts.URL+"/updates/soundtouch?serialnumber=X")
	if code != 200 || strings.Contains(body, "<DEVICE") {
		t.Fatalf("default index must be empty: %d %s", code, body)
	}
}

func TestSWUpdateOptIn(t *testing.T) {
	e, st, ts := newEmu(t)
	ctx := context.Background()

	if err := os.MkdirAll(e.opts.FirmwareDir, 0o750); err != nil {
		t.Fatal(err)
	}

	file := "Update_ti_27.0.6.46330.5043500.scm.stu"
	if err := os.WriteFile(filepath.Join(e.opts.FirmwareDir, file), []byte("firmware-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}

	// The test client connects from 127.0.0.1.
	if err := st.UpsertDevice(ctx, store.Device{DeviceID: "0CB2B7300030", Type: "SoundTouch 30", Host: "127.0.0.1", HTTPPort: 8090, LastSeen: time.Now()}); err != nil {
		t.Fatal(err)
	}

	if err := ApproveFirmware(ctx, st, e.opts.FirmwareDir, "0CB2B7300030", "../etc/passwd", "test"); err == nil {
		t.Fatal("path traversal must be rejected")
	}

	if err := ApproveFirmware(ctx, st, e.opts.FirmwareDir, "0CB2B7300030", "missing.stu", "test"); err == nil {
		t.Fatal("missing file must be rejected")
	}

	if err := ApproveFirmware(ctx, st, e.opts.FirmwareDir, "0CB2B7300030", file, "test"); err != nil {
		t.Fatal(err)
	}

	_, body := get(t, ts.URL+"/updates/soundtouch")
	if !strings.Contains(body, `ID="0x0924"`) || !strings.Contains(body, `REVISION="27.0.6.46330.5043500"`) || !strings.Contains(body, `LENGTH="14"`) {
		t.Fatalf("index = %s", body)
	}

	start := strings.Index(body, `URLPATH="`) + len(`URLPATH="`)
	urlPath := body[start : start+strings.Index(body[start:], `"`)]

	code, fw := get(t, ts.URL+"/"+urlPath+"/"+file)
	if code != 200 || fw != "firmware-bytes" {
		t.Fatalf("file = %d %q", code, fw)
	}

	if err := RevokeFirmware(ctx, st, "0CB2B7300030"); err != nil {
		t.Fatal(err)
	}

	if _, body := get(t, ts.URL+"/updates/soundtouch"); strings.Contains(body, "<DEVICE") {
		t.Fatal("revoked approval still served")
	}
}

func TestVersionFromFileName(t *testing.T) {
	for in, want := range map[string]string{
		"Update_ti_27.0.6.46330.5043500.scm.stu":       "27.0.6.46330.5043500",
		"Update_ti_27_00_06_46330_5043500_scm_stu.stu": "27.0.6.46330.5043500",
	} {
		if got := versionFromFileName(in); got != want {
			t.Errorf("%s -> %s", in, got)
		}
	}
}
