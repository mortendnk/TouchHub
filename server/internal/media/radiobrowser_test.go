package media

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mortendnk/touchhub/server/internal/store"
)

func TestRadioBrowserSearch(t *testing.T) {
	var calls atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)

		if r.URL.Path != "/json/stations/search" {
			t.Errorf("path = %s", r.URL.Path)
		}

		q := r.URL.Query()
		if q.Get("name") != "bob" || q.Get("countrycode") != "DE" || q.Get("hidebroken") != "true" {
			t.Errorf("query = %s", r.URL.RawQuery)
		}

		_, _ = io.WriteString(w, `[
			{"stationuuid":"1","name":" Radio BOB! ","url":"http://x/bob.m3u","url_resolved":"http://stream/bob","favicon":"http://img/bob.png","countrycode":"DE","tags":"rock","codec":"MP3","bitrate":128,"hls":0},
			{"stationuuid":"2","name":"BOB dup","url":"http://stream/bob","url_resolved":"","codec":"MP3"},
			{"stationuuid":"3","name":"HLS","url":"http://stream/x.m3u8","url_resolved":"http://stream/x.m3u8","codec":"AAC","hls":1}
		]`)
	}))
	defer srv.Close()

	rb := &RadioBrowser{BaseURL: srv.URL}

	list, err := rb.Search(context.Background(), SearchQuery{Name: "bob", Country: "de"})
	if err != nil {
		t.Fatal(err)
	}

	if len(list) != 2 {
		t.Fatalf("want 2 stations (duplicate stream dropped), got %+v", list)
	}

	if list[0].Name != "Radio BOB!" || list[0].StreamURL != "http://stream/bob" || list[0].Codec != "MP3 128k" ||
		list[0].ID != store.StationID("http://stream/bob") || list[0].Source != "radiobrowser" {
		t.Errorf("station 0 = %+v", list[0])
	}

	if !list[1].HLS {
		t.Errorf("station 1 should be HLS: %+v", list[1])
	}

	if _, err := rb.Search(context.Background(), SearchQuery{Name: "bob", Country: "DE"}); err != nil {
		t.Fatal(err)
	}

	if calls.Load() != 1 {
		t.Errorf("second search should come from the cache, server calls = %d", calls.Load())
	}
}

func TestICYReader(t *testing.T) {
	block := func(s string) []byte {
		n := (len(s) + 15) / 16
		b := make([]byte, 1+n*16)
		b[0] = byte(n)
		copy(b[1:], s)

		return b
	}

	var stream bytes.Buffer
	stream.WriteString("AAAA")
	stream.Write(block("StreamTitle='Artist - Song';StreamUrl='';"))
	stream.WriteString("BBBB")
	stream.Write([]byte{0}) // empty block: title unchanged
	stream.WriteString("CC")

	raw := stream.Bytes()

	var titles []string

	out, err := io.ReadAll(newICYReader(bytes.NewReader(raw), 4, false, func(s string, ok bool) {
		if ok {
			titles = append(titles, s)
		}
	}))
	if err != nil {
		t.Fatal(err)
	}

	if string(out) != "AAAABBBBCC" {
		t.Errorf("stripped stream = %q", out)
	}

	if strings.Join(titles, "|") != "Artist - Song" {
		t.Errorf("titles = %v", titles)
	}

	kept, err := io.ReadAll(newICYReader(bytes.NewReader(raw), 4, true, nil))
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(kept, raw) {
		t.Errorf("passthrough changed the stream")
	}

	var board TitleBoard

	changes := 0
	board.OnChange = func(string, string) { changes++ }
	board.observe("s1", "A", true)
	board.observe("s1", "", false)
	board.observe("s1", "A", true)

	if board.Title("s1") != "A" || changes != 1 {
		t.Errorf("title = %q, changes = %d", board.Title("s1"), changes)
	}
}
