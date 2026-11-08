package library

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalFolder(t *testing.T) {
	dir := t.TempDir()
	l := &Local{Dir: dir, PublicURL: "http://hub.test:8000", Secret: []byte("k")}

	if _, err := l.Mkdir("", "Rock"); err != nil {
		t.Fatal(err)
	}

	if _, err := l.Save("Rock", "01 - Song One.mp3", strings.NewReader("ID3abc"), 1<<20); err != nil {
		t.Fatal(err)
	}

	if _, err := l.Save("Rock", "Band - Song Two.flac", strings.NewReader("fLaC"), 1<<20); err != nil {
		t.Fatal(err)
	}

	if _, err := l.Save("Rock", "cover.jpg", strings.NewReader("x"), 1<<20); err == nil {
		t.Error("non-audio upload accepted")
	}

	if _, err := l.Save("../..", "evil.mp3", strings.NewReader("x"), 1<<20); err != nil {
		t.Fatal(err) // cleaned into the library root, never outside
	}

	if _, err := os.Stat(filepath.Join(dir, "evil.mp3")); err != nil {
		t.Errorf("escaping upload must land inside the library: %v", err)
	}

	if _, err := l.Save("", "big.mp3", strings.NewReader(strings.Repeat("x", 100)), 10); err == nil {
		t.Error("oversized upload accepted")
	}

	root, err := l.Browse("")
	if err != nil || len(root) != 2 || !root[0].Container || root[0].Title != "Rock" {
		t.Fatalf("root = %+v, %v", root, err)
	}

	items, err := l.Browse("Rock")
	if err != nil || len(items) != 2 {
		t.Fatalf("Rock = %+v, %v", items, err)
	}

	if items[0].Title != "Song One" || items[0].Artist != "" || items[1].Title != "Song Two" || items[1].Artist != "Band" || items[1].Album != "Rock" {
		t.Errorf("titles = %+v", items)
	}

	if got, err := l.Browse("../"); err == nil && len(got) != len(root) {
		t.Errorf("browsing above the root must show the root: %+v", got)
	}

	// Signed links serve the file; a wrong signature does not.
	srv := httptest.NewServer(http.HandlerFunc(l.ServeTrack))
	defer srv.Close()

	good := strings.Replace(items[0].URL, "http://hub.test:8000", srv.URL, 1)

	resp, err := http.Get(good)
	if err != nil {
		t.Fatal(err)
	}

	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()

	if resp.StatusCode != http.StatusOK || string(body) != "ID3abc" || resp.Header.Get("Content-Type") != "audio/mpeg" {
		t.Errorf("signed link: %d %q %s", resp.StatusCode, body, resp.Header.Get("Content-Type"))
	}

	bad := strings.Replace(good, "/media/library/", "/media/library/0", 1)
	if resp, _ := http.Get(bad); resp == nil || resp.StatusCode != http.StatusNotFound {
		t.Error("bad signature served")
	}

	if err := l.Delete("Rock"); err == nil {
		t.Error("non-empty folder deleted")
	}

	if err := l.Delete("Rock/01 - Song One.mp3"); err != nil {
		t.Error(err)
	}
}

const description = `<?xml version="1.0"?><root xmlns="urn:schemas-upnp-org:device-1-0"><device>
<deviceType>urn:schemas-upnp-org:device:MediaServer:1</deviceType><friendlyName>FRITZ!Box Media</friendlyName>
<modelName>AVM</modelName><UDN>uuid:abc-123</UDN><serviceList><service>
<serviceType>urn:schemas-upnp-org:service:ContentDirectory:1</serviceType><controlURL>/ctl/cd</controlURL></service></serviceList></device></root>`

func browseAnswer(didl string) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><u:BrowseResponse xmlns:u="urn:schemas-upnp-org:service:ContentDirectory:1"><Result>`)
	b.WriteString(xmlEsc(didl))
	b.WriteString(`</Result><NumberReturned>1</NumberReturned></u:BrowseResponse></s:Body></s:Envelope>`)

	return b.String()
}

// FakeMediaServer is a minimal DLNA server for tests.
func FakeMediaServer(t *testing.T) *httptest.Server {
	t.Helper()

	var srv *httptest.Server

	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/desc.xml":
			_, _ = io.WriteString(w, description)
		case "/ctl/cd":
			raw, _ := io.ReadAll(r.Body)
			if strings.Contains(string(raw), "<ObjectID>0</ObjectID>") {
				_, _ = io.WriteString(w, browseAnswer(`<DIDL-Lite xmlns="urn:schemas-upnp-org:metadata-1-0/DIDL-Lite/" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:upnp="urn:schemas-upnp-org:metadata-1-0/upnp/"><container id="1$4"><dc:title>Musik</dc:title></container></DIDL-Lite>`))
				return
			}

			_, _ = io.WriteString(w, browseAnswer(`<DIDL-Lite xmlns="urn:schemas-upnp-org:metadata-1-0/DIDL-Lite/" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:upnp="urn:schemas-upnp-org:metadata-1-0/upnp/">`+
				`<item id="t1"><dc:title>Erster</dc:title><upnp:artist>Band</upnp:artist><upnp:class>object.item.audioItem.musicTrack</upnp:class><res protocolInfo="http-get:*:audio/mpeg:*">`+srv.URL+`/a.mp3</res></item>`+
				`<item id="t2"><dc:title>Zweiter</dc:title><dc:creator>Solo</dc:creator><upnp:class>object.item.audioItem.musicTrack</upnp:class><res protocolInfo="http-get:*:audio/mpeg:*">`+srv.URL+`/b.mp3</res></item>`+
				`<item id="p1"><dc:title>Foto</dc:title><upnp:class>object.item.imageItem.photo</upnp:class><res protocolInfo="http-get:*:image/jpeg:*">`+srv.URL+`/p.jpg</res></item>`+
				`</DIDL-Lite>`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	return srv
}

func TestDLNA(t *testing.T) {
	ms := FakeMediaServer(t)

	s, err := DescribeServer(context.Background(), ms.URL+"/desc.xml")
	if err != nil {
		t.Fatal(err)
	}

	if s.ID != "dlna:abc-123" || s.Name != "FRITZ!Box Media" || s.ControlURL != ms.URL+"/ctl/cd" {
		t.Fatalf("server = %+v", s)
	}

	lib := &Library{Local: &Local{Dir: t.TempDir()}, Search: func(context.Context) ([]Server, error) { return []Server{s}, nil }}

	src := lib.Sources(context.Background(), true)
	if len(src) != 2 || src[1].ID != s.ID || src[1].Kind != "dlna" {
		t.Fatalf("sources = %+v", src)
	}

	root, err := lib.Browse(context.Background(), s.ID, "")
	if err != nil || len(root) != 1 || !root[0].Container {
		t.Fatalf("root = %+v %v", root, err)
	}

	tracks, err := lib.Tracks(context.Background(), s.ID, root[0].ID)
	if err != nil || len(tracks) != 2 || tracks[0].Artist != "Band" || tracks[1].Artist != "Solo" {
		t.Fatalf("tracks = %+v %v", tracks, err)
	}
}
