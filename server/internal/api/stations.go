package api

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/mortendnk/touchhub/server/internal/events"
	"github.com/mortendnk/touchhub/server/internal/media"
	"github.com/mortendnk/touchhub/server/internal/store"
)

func (s *Server) radioSearch(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))

	query := media.SearchQuery{Name: q.Get("name"), Country: q.Get("country"), Tag: q.Get("tag"), Codec: q.Get("codec"), Limit: limit}
	if query.Name == "" && query.Country == "" && query.Tag == "" && query.Codec == "" {
		writeError(w, http.StatusBadRequest, errors.New("give at least one of name, country, tag, codec"))
		return
	}

	list, err := s.Radio.Search(r.Context(), query)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}

	// Mark what is already stored, so the UI can show favorites.
	known, _ := s.Store.ListStations(r.Context(), false)
	fav := map[string]bool{}

	for _, st := range known {
		fav[st.ID] = st.Favorite
	}

	for i := range list {
		list[i].Favorite = fav[list[i].ID]
	}

	writeJSON(w, http.StatusOK, list)
}

// StationView adds what clients need for display.
type StationView struct {
	store.Station
	ProxyURL    string `json:"proxy_url"`
	StreamTitle string `json:"stream_title,omitempty"`
}

func (s *Server) view(st store.Station) StationView {
	v := StationView{Station: st, ProxyURL: media.StreamURL(s.PublicURL, st.ID)}
	if s.Streams != nil && s.Streams.Titles != nil {
		v.StreamTitle = s.Streams.Titles.Title(st.ID)
	}

	return v
}

func (s *Server) listStations(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListStations(r.Context(), r.URL.Query().Get("favorites") == "true" || r.URL.Query().Get("favorites") == "1")
	if err != nil {
		writeErr(w, err)
		return
	}

	out := make([]StationView, 0, len(list))
	for _, st := range list {
		out = append(out, s.view(st))
	}

	writeJSON(w, http.StatusOK, out)
}

func (s *Server) getStation(w http.ResponseWriter, r *http.Request) {
	st, err := s.Store.GetStation(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, err)
		return
	}

	writeJSON(w, http.StatusOK, s.view(st))
}

// saveStation stores a station from a search result or a custom stream URL.
func (s *Server) saveStation(w http.ResponseWriter, r *http.Request) {
	var req store.Station
	if !decodeBody(w, r, &req) {
		return
	}

	req.StreamURL = strings.TrimSpace(req.StreamURL)

	u, err := url.Parse(req.StreamURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		writeError(w, http.StatusBadRequest, errors.New("stream_url must be an http or https URL"))
		return
	}

	if req.Source == "" {
		req.Source = "manual"
	}

	req.ID = "" // always derived from the stream URL
	fav := req.Favorite

	st, err := s.Store.UpsertStation(r.Context(), req)
	if err != nil {
		writeErr(w, err)
		return
	}

	if fav && !st.Favorite {
		if err := s.Store.SetFavorite(r.Context(), st.ID, true); err == nil {
			st.Favorite = true
		}
	}

	s.Hub.Publish(events.Event{Type: events.TypeStations})
	writeJSON(w, http.StatusOK, s.view(st))
}

func (s *Server) updateStation(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	var req struct {
		Name     *string `json:"name,omitempty"`
		Favorite *bool   `json:"favorite,omitempty"`
	}
	if !decodeBody(w, r, &req) {
		return
	}

	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" {
			writeError(w, http.StatusBadRequest, errors.New("name must not be empty"))
			return
		}

		if err := s.Store.RenameStation(r.Context(), id, name); err != nil {
			writeErr(w, err)
			return
		}
	}

	if req.Favorite != nil {
		if err := s.Store.SetFavorite(r.Context(), id, *req.Favorite); err != nil {
			writeErr(w, err)
			return
		}
	}

	s.Hub.Publish(events.Event{Type: events.TypeStations})
	s.getStation(w, r)
}

func (s *Server) deleteStation(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	// A station still sitting on a hardware preset would leave a dead
	// button behind.
	for _, d := range s.Devices.List() {
		for _, p := range d.Presets {
			if p.StationID == id && r.URL.Query().Get("force") != "true" {
				writeError(w, http.StatusConflict, errors.New("station is on preset "+strconv.Itoa(p.Slot)+" of "+d.Name+"; use force=true to delete anyway"))
				return
			}
		}
	}

	if err := s.Store.DeleteStation(r.Context(), id); err != nil {
		writeErr(w, err)
		return
	}

	s.Hub.Publish(events.Event{Type: events.TypeStations})
	ok(w)
}

// stationArt serves the station logo from a disk cache (radio-browser
// favicons live on many slow or flaky hosts).
func (s *Server) stationArt(w http.ResponseWriter, r *http.Request) {
	st, err := s.Store.GetStation(r.Context(), chi.URLParam(r, "id"))
	if err != nil || st.ImageURL == "" {
		http.NotFound(w, r)
		return
	}

	sum := sha256.Sum256([]byte(st.ImageURL))
	name := hex.EncodeToString(sum[:12])

	dir := s.ArtDir
	if dir == "" {
		dir = filepath.Join(os.TempDir(), "touchhub-art")
	}

	for _, ext := range []string{".png", ".jpg", ".gif", ".webp", ".svg", ".ico", ".img"} {
		p := filepath.Join(dir, name+ext)
		if fi, err := os.Stat(p); err == nil && time.Since(fi.ModTime()) < 30*24*time.Hour {
			w.Header().Set("Cache-Control", "public, max-age=86400")
			w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
			http.ServeFile(w, r, p)

			return
		}
	}

	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, st.ImageURL, nil)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	req.Header.Set("User-Agent", "TouchHub/1.0")

	resp, err := (&http.Client{Timeout: 8 * time.Second}).Do(req)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer resp.Body.Close()

	ct, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(ct, "image/") {
		http.NotFound(w, r)
		return
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		http.NotFound(w, r)
		return
	}

	ext := map[string]string{
		"image/png": ".png", "image/jpeg": ".jpg", "image/gif": ".gif", "image/webp": ".webp",
		"image/svg+xml": ".svg", "image/x-icon": ".ico", "image/vnd.microsoft.icon": ".ico",
	}[ct]
	if ext == "" {
		ext = ".img"
	}

	if err := os.MkdirAll(dir, 0o750); err == nil {
		_ = os.WriteFile(filepath.Join(dir, name+ext), data, 0o640)
	}

	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "public, max-age=86400")
	// SVG from foreign hosts must not run scripts in our origin.
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	_, _ = w.Write(data)
}
