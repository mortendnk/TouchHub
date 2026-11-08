package media

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/mortendnk/touchhub/server/internal/store"
)

func TestStreamProxyPassthroughAndPlaylist(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/live.mp3":
			w.Header().Set("Content-Type", "audio/mpeg")
			w.Header().Set("icy-name", "Test FM")
			_, _ = io.WriteString(w, "MP3DATA")
		case "/list.pls":
			_, _ = io.WriteString(w, "[playlist]\nFile1=http://"+r.Host+"/live.mp3\nNumberOfEntries=1\n")
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	st, err := store.Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	ctx := context.Background()
	direct, _ := st.UpsertStation(ctx, store.Station{Name: "Direct", StreamURL: upstream.URL + "/live.mp3"})
	pls, _ := st.UpsertStation(ctx, store.Station{Name: "PLS", StreamURL: upstream.URL + "/list.pls"})

	r := chi.NewRouter()
	(&StreamProxy{Store: st}).Mount(r)

	hub := httptest.NewServer(r)
	defer hub.Close()

	for _, id := range []string{direct.ID, pls.ID} {
		resp, err := http.Get(hub.URL + "/stream/" + id) //nolint:noctx
		if err != nil {
			t.Fatal(err)
		}

		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()

		if string(body) != "MP3DATA" || resp.Header.Get("Icy-Name") != "Test FM" || resp.Header.Get("Content-Type") != "audio/mpeg" {
			t.Errorf("%s: body=%q headers=%v", id, body, resp.Header)
		}
	}

	resp, err := http.Get(hub.URL + "/stream/unknown") //nolint:noctx
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("unknown station = %d", resp.StatusCode)
	}
}

func TestFirstPlaylistEntry(t *testing.T) {
	for in, want := range map[string]string{
		"#EXTM3U\n#EXTINF:-1,X\nhttp://a/b.mp3\n": "http://a/b.mp3",
		"[playlist]\nFile1=https://c/d\n":         "https://c/d",
	} {
		got, err := firstPlaylistEntry(strings.NewReader(in))
		if err != nil || got != want {
			t.Errorf("%q -> %q, %v", in, got, err)
		}
	}

	if _, err := firstPlaylistEntry(strings.NewReader("#EXTM3U\n")); err == nil {
		t.Error("empty playlist must fail")
	}
}

func TestOrionLocationRoundTrip(t *testing.T) {
	loc := OrionLocation("http://hub:8000/", "abc123", "Radio BOB!", "")

	st, ok := ResolveForeignStation(loc)
	if !ok || st.StreamURL != "http://hub:8000/stream/abc123" || st.Name != "Radio BOB!" || st.Via != "hub" {
		t.Fatalf("round trip = %+v %v (%s)", st, ok, loc)
	}
}
