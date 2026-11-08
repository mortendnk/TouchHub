// Package library is TouchHub's music library: a folder on the server (with
// upload) and the DLNA media servers of the home network (NAS, FRITZ!Box).
// Speakers play its tracks over UPnP; a queue moves on to the next track.
package library

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// Item is a folder (Container) or a track.
type Item struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Container bool   `json:"container"`
	Artist    string `json:"artist,omitempty"`
	Album     string `json:"album,omitempty"`
	Size      int64  `json:"size,omitempty"`
	Mime      string `json:"mime,omitempty"`
	URL       string `json:"-"` // what the speaker fetches
}

// Audio types the speakers can decode.
var audioTypes = map[string]string{
	".mp3": "audio/mpeg", ".m4a": "audio/mp4", ".aac": "audio/aac", ".flac": "audio/flac",
	".wav": "audio/wav", ".ogg": "audio/ogg", ".wma": "audio/x-ms-wma",
}

// MimeFor returns the audio type of a file name, "" if it is no audio file.
func MimeFor(name string) string { return audioTypes[strings.ToLower(filepath.Ext(name))] }

// ErrNotFound is returned for unknown paths and IDs.
var ErrNotFound = errors.New("not found")

// ErrInvalid is returned for bad names and paths.
var ErrInvalid = errors.New("invalid library path")

// TrackPath is where speakers fetch local tracks: /media/library/<sig>/<path>.
const TrackPath = "/media/library/"

// Local is a folder on the server.
type Local struct {
	Dir       string
	PublicURL string
	Secret    []byte // signs track URLs, so the folder is not open to the LAN
}

// NewSecret returns a random signing key.
func NewSecret() []byte {
	b := make([]byte, 32)
	_, _ = rand.Read(b)

	return b
}

// clean turns a library ID into a relative slash path, refusing escapes.
func clean(id string) (string, error) {
	id = strings.TrimPrefix(path.Clean("/"+strings.ReplaceAll(id, "\\", "/")), "/")
	if strings.HasPrefix(id, "..") {
		return "", ErrInvalid
	}

	return id, nil
}

func (l *Local) abs(id string) (string, error) {
	rel, err := clean(id)
	if err != nil {
		return "", err
	}

	return filepath.Join(l.Dir, filepath.FromSlash(rel)), nil
}

// Browse lists a folder: subfolders first, then audio files, by name.
func (l *Local) Browse(id string) ([]Item, error) {
	dir, err := l.abs(id)
	if err != nil {
		return nil, err
	}

	if err := os.MkdirAll(l.Dir, 0o750); err != nil {
		return nil, err
	}

	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotFound
	} else if err != nil {
		return nil, err
	}

	rel, _ := clean(id)
	out := []Item{}

	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}

		child := path.Join(rel, name)

		if e.IsDir() {
			out = append(out, Item{ID: child, Title: name, Container: true})
			continue
		}

		mime := MimeFor(name)
		if mime == "" {
			continue
		}

		info, _ := e.Info()

		it := Item{ID: child, Title: strings.TrimSuffix(name, filepath.Ext(name)), Mime: mime, URL: l.TrackURL(child)}
		if info != nil {
			it.Size = info.Size()
		}

		it.Artist, it.Title = splitArtist(it.Title)
		it.Album = path.Base(rel)

		if rel == "" {
			it.Album = ""
		}

		out = append(out, it)
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Container != out[j].Container {
			return out[i].Container
		}

		return strings.ToLower(out[i].ID) < strings.ToLower(out[j].ID)
	})

	return out, nil
}

// splitArtist reads "Artist - Title" file names; a leading track number
// ("01 Title", "01. Title", "01 - Artist - Title") is dropped first.
func splitArtist(name string) (artist, title string) {
	title = strings.TrimSpace(name)

	if rest := strings.TrimLeft(title, "0123456789"); rest != title && len(title)-len(rest) <= 3 {
		if rest = strings.TrimLeft(rest, " .-_"); rest != "" {
			title = rest
		}
	}

	if a, t, ok := strings.Cut(title, " - "); ok && strings.TrimSpace(t) != "" {
		artist, title = strings.TrimSpace(a), strings.TrimSpace(t)
	}

	return artist, title
}

func (l *Local) sign(rel string) string {
	m := hmac.New(sha256.New, l.Secret)
	m.Write([]byte(rel))

	return hex.EncodeToString(m.Sum(nil))[:24]
}

// TrackURL is the signed http URL of a local track.
func (l *Local) TrackURL(rel string) string {
	parts := strings.Split(rel, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}

	return strings.TrimSuffix(l.PublicURL, "/") + TrackPath + l.sign(rel) + "/" + strings.Join(parts, "/")
}

// ServeTrack answers GET /media/library/<sig>/<path>.
func (l *Local) ServeTrack(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, TrackPath)

	sig, raw, ok := strings.Cut(rest, "/")
	if !ok {
		http.NotFound(w, r)
		return
	}

	rel, err := clean(raw)
	if err != nil || rel == "" || !hmac.Equal([]byte(sig), []byte(l.sign(rel))) || MimeFor(rel) == "" {
		http.NotFound(w, r)
		return
	}

	p, _ := l.abs(rel)

	f, err := os.Open(p) //nolint:gosec // path is signed and cleaned
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil || st.IsDir() {
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Content-Type", MimeFor(rel))
	http.ServeContent(w, r, st.Name(), st.ModTime(), f)
}

// validName refuses path separators and hidden or empty names.
func validName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\:*?"<>|`) || strings.HasPrefix(name, ".") || len(name) > 200 {
		return "", fmt.Errorf("%w: %q", ErrInvalid, name)
	}

	return name, nil
}

// Save stores an uploaded audio file in folder dir and returns its item.
func (l *Local) Save(dir, name string, src io.Reader, maxBytes int64) (Item, error) {
	name, err := validName(filepath.Base(strings.ReplaceAll(name, "\\", "/")))
	if err != nil {
		return Item{}, err
	}

	if MimeFor(name) == "" {
		return Item{}, fmt.Errorf("%w: %s is no supported audio file (mp3, m4a, aac, flac, wav, ogg, wma)", ErrInvalid, name)
	}

	target, err := l.abs(path.Join(dir, name))
	if err != nil {
		return Item{}, err
	}

	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return Item{}, err
	}

	tmp, err := os.CreateTemp(filepath.Dir(target), ".upload-*")
	if err != nil {
		return Item{}, err
	}
	defer os.Remove(tmp.Name())

	n, err := io.Copy(tmp, io.LimitReader(src, maxBytes+1))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}

	if err != nil {
		return Item{}, err
	}

	if n > maxBytes {
		return Item{}, fmt.Errorf("%w: file larger than %d MB", ErrInvalid, maxBytes>>20)
	}

	if err := os.Rename(tmp.Name(), target); err != nil {
		return Item{}, err
	}

	rel, _ := clean(path.Join(dir, name))

	return Item{ID: rel, Title: name, Size: n, Mime: MimeFor(name), URL: l.TrackURL(rel)}, nil
}

// Mkdir creates a subfolder.
func (l *Local) Mkdir(dir, name string) (Item, error) {
	name, err := validName(name)
	if err != nil {
		return Item{}, err
	}

	p, err := l.abs(path.Join(dir, name))
	if err != nil {
		return Item{}, err
	}

	if err := os.MkdirAll(p, 0o750); err != nil {
		return Item{}, err
	}

	rel, _ := clean(path.Join(dir, name))

	return Item{ID: rel, Title: name, Container: true}, nil
}

// Delete removes a track or an empty folder.
func (l *Local) Delete(id string) error {
	rel, err := clean(id)
	if err != nil || rel == "" {
		return ErrInvalid
	}

	p, _ := l.abs(rel)
	if err := os.Remove(p); errors.Is(err, os.ErrNotExist) {
		return ErrNotFound
	} else if err != nil {
		return fmt.Errorf("%w: %w (folders must be empty)", ErrInvalid, err)
	}

	return nil
}
