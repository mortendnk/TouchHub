package media

import (
	"io"
	"strings"
	"sync"
	"time"
)

// icyReader walks an ICY stream with in-band metadata (a metadata block
// after every metaint audio bytes). It reports each StreamTitle and either
// passes the stream through unchanged (the speaker asked for metadata) or
// strips the metadata blocks (it did not, but TouchHub wants the titles).
type icyReader struct {
	src      io.Reader
	metaint  int
	keepMeta bool
	onTitle  func(title string, ok bool) // ok=false: empty block, title unchanged

	audioLeft int    // audio bytes until the next metadata block
	pending   []byte // bytes ready for the caller
	buf       []byte
}

func newICYReader(src io.Reader, metaint int, keepMeta bool, onTitle func(string, bool)) *icyReader {
	return &icyReader{src: src, metaint: metaint, keepMeta: keepMeta, onTitle: onTitle, audioLeft: metaint, buf: make([]byte, 16<<10)}
}

func (r *icyReader) Read(p []byte) (int, error) {
	for len(r.pending) == 0 {
		if err := r.fill(); err != nil {
			return 0, err
		}
	}

	n := copy(p, r.pending)
	r.pending = r.pending[n:]

	return n, nil
}

// fill reads the next audio chunk or metadata block into pending.
func (r *icyReader) fill() error {
	if r.audioLeft > 0 {
		want := min(r.audioLeft, len(r.buf))

		n, err := r.src.Read(r.buf[:want])
		r.audioLeft -= n
		r.pending = r.buf[:n]

		if n > 0 {
			return nil
		}

		return err
	}

	// Metadata block: one length byte (x16), then the text.
	var lenByte [1]byte
	if _, err := io.ReadFull(r.src, lenByte[:]); err != nil {
		return err
	}

	meta := make([]byte, int(lenByte[0])*16)
	if _, err := io.ReadFull(r.src, meta); err != nil {
		return err
	}

	r.audioLeft = r.metaint

	if r.onTitle != nil {
		t, ok := streamTitle(string(meta))
		r.onTitle(t, ok)
	}

	if r.keepMeta {
		r.pending = append(lenByte[:], meta...)
	}

	return nil
}

// streamTitle extracts StreamTitle='...'; from an ICY metadata block.
func streamTitle(meta string) (string, bool) {
	meta = strings.TrimRight(meta, "\x00")

	const key = "StreamTitle='"

	i := strings.Index(meta, key)
	if i < 0 {
		return "", false
	}

	rest := meta[i+len(key):]

	j := strings.Index(rest, "';")
	if j < 0 {
		j = strings.LastIndex(rest, "'")
	}

	if j < 0 {
		return "", false
	}

	return strings.TrimSpace(rest[:j]), true
}

// TitleBoard remembers the latest StreamTitle per station.
type TitleBoard struct {
	mu     sync.Mutex
	titles map[string]titleEntry
	// OnChange is called when a station's title changes.
	OnChange func(stationID, title string)
}

type titleEntry struct {
	title string
	at    time.Time
}

// observe records a metadata block; ok=false only refreshes the timestamp
// (many servers send empty blocks while the title is unchanged).
func (b *TitleBoard) observe(stationID, title string, ok bool) {
	b.mu.Lock()
	if b.titles == nil {
		b.titles = map[string]titleEntry{}
	}

	old := b.titles[stationID]
	if !ok {
		title = old.title
	}

	b.titles[stationID] = titleEntry{title: title, at: time.Now()}
	cb := b.OnChange
	b.mu.Unlock()

	if cb != nil && old.title != title {
		cb(stationID, title)
	}
}

// Title returns the latest title of a station, if it is fresh (titles of
// streams nobody listens to any more expire after 10 minutes).
func (b *TitleBoard) Title(stationID string) string {
	b.mu.Lock()
	defer b.mu.Unlock()

	e, ok := b.titles[stationID]
	if !ok || time.Since(e.at) > 10*time.Minute {
		return ""
	}

	return e.title
}
