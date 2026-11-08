package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gesellix/bose-soundtouch/pkg/models"
	"github.com/go-chi/chi/v5"

	"github.com/mortendnk/touchhub/server/internal/devices"
	"github.com/mortendnk/touchhub/server/internal/library"
	"github.com/mortendnk/touchhub/server/internal/media"
	"github.com/mortendnk/touchhub/server/internal/store"
)

// ---- music library ----

func libErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, library.ErrNotFound):
		writeError(w, http.StatusNotFound, err)
	case errors.Is(err, library.ErrInvalid):
		writeError(w, http.StatusBadRequest, err)
	default:
		writeError(w, http.StatusBadGateway, err)
	}
}

func (s *Server) librarySources(w http.ResponseWriter, r *http.Request) {
	if s.Library == nil {
		writeError(w, http.StatusServiceUnavailable, errors.New("music library not configured"))
		return
	}

	writeJSON(w, http.StatusOK, s.Library.Sources(r.Context(), r.URL.Query().Get("refresh") != ""))
}

func (s *Server) libraryBrowse(w http.ResponseWriter, r *http.Request) {
	items, err := s.Library.Browse(r.Context(), r.URL.Query().Get("source"), r.URL.Query().Get("id"))
	if err != nil {
		libErr(w, err)
		return
	}

	writeJSON(w, http.StatusOK, items)
}

func (s *Server) libraryUpload(w http.ResponseWriter, r *http.Request) {
	limit := s.MaxUploadBytes
	if limit <= 0 {
		limit = 500 << 20
	}

	r.Body = http.MaxBytesReader(w, r.Body, limit*20+1<<20)

	mr, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	dir := r.URL.Query().Get("dir")
	saved := []library.Item{}

	for {
		part, err := mr.NextPart()
		if err != nil {
			break
		}

		if part.FormName() != "file" || part.FileName() == "" {
			continue
		}

		it, err := s.Library.Local.Save(dir, part.FileName(), part, limit)
		if err != nil {
			libErr(w, err)
			return
		}

		saved = append(saved, it)
	}

	if len(saved) == 0 {
		writeError(w, http.StatusBadRequest, errors.New("no file in field \"file\""))
		return
	}

	s.logger().Info("library upload", "dir", dir, "files", len(saved), "remote", clientAddr(r))
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) libraryFolder(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Dir  string `json:"dir"`
		Name string `json:"name"`
	}
	if !decodeBody(w, r, &req) {
		return
	}

	it, err := s.Library.Local.Mkdir(req.Dir, req.Name)
	if err != nil {
		libErr(w, err)
		return
	}

	writeJSON(w, http.StatusOK, it)
}

func (s *Server) libraryDelete(w http.ResponseWriter, r *http.Request) {
	if err := s.Library.Local.Delete(r.URL.Query().Get("id")); err != nil {
		libErr(w, err)
		return
	}

	ok(w)
}

// LibraryPlayRequest plays a folder from the beginning or from one track.
type LibraryPlayRequest struct {
	Source    string `json:"source"`
	Container string `json:"container"`
	Item      string `json:"item,omitempty"`
}

func (s *Server) libraryPlay(w http.ResponseWriter, r *http.Request) {
	var req LibraryPlayRequest
	if !decodeBody(w, r, &req) {
		return
	}

	tracks, err := s.Library.Tracks(r.Context(), req.Source, req.Container)
	if err != nil {
		libErr(w, err)
		return
	}

	start := slices.IndexFunc(tracks, func(t library.Track) bool { return t.ID == req.Item })

	s.control(w, r, func(ctx context.Context, id string, _ devices.State) error {
		if err := s.Player.Play(ctx, id, tracks, max(start, 0)); err != nil {
			return err
		}

		time.Sleep(300 * time.Millisecond)

		return nil
	})
}

func (s *Server) getQueue(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.Player.State(chi.URLParam(r, "id")))
}

func (s *Server) queueAction(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action string `json:"action"` // next, prev, stop
	}
	if !decodeBody(w, r, &req) {
		return
	}

	s.control(w, r, func(ctx context.Context, id string, _ devices.State) error {
		switch req.Action {
		case "next":
			return s.Player.Skip(ctx, id, 1)
		case "prev":
			return s.Player.Skip(ctx, id, -1)
		case "shuffle_on", "shuffle_off":
			return s.Player.SetShuffle(id, req.Action == "shuffle_on")
		case "repeat_off", "repeat_all", "repeat_one":
			return s.Player.SetRepeat(id, strings.TrimPrefix(req.Action, "repeat_"))
		case "stop":
			s.Player.Stop(id)

			ep, err := s.Devices.Endpoint(id)
			if err != nil {
				return err
			}

			return devices.StopUPnP(ctx, ep, s.timeout())
		}

		return fmt.Errorf("%w: action must be next, prev, stop, shuffle_on/off or repeat_off/all/one", errBadRequest)
	})
}

// queueKey routes NEXT/PREV of the transport buttons to an active queue.
func (s *Server) queueKey(ctx context.Context, id, key string) (bool, error) {
	if s.Player == nil || !s.Player.Active(id) {
		return false, nil
	}

	switch key {
	case "NEXT_TRACK":
		return true, s.Player.Skip(ctx, id, 1)
	case "PREV_TRACK":
		return true, s.Player.Skip(ctx, id, -1)
	case "SHUFFLE_ON", "SHUFFLE_OFF":
		return true, s.Player.SetShuffle(id, key == "SHUFFLE_ON")
	case "REPEAT_OFF", "REPEAT_ALL", "REPEAT_ONE":
		return true, s.Player.SetRepeat(id, strings.ToLower(strings.TrimPrefix(key, "REPEAT_")))
	}

	return false, nil
}

// ---- announcements over UPnP ----

// The speakers' own /speaker endpoint needs a Bose developer key and hangs
// without one (it took a real ST20 off the network). Announcements therefore
// play over UPnP and TouchHub restores what the speaker did before.

var announceLocks sync.Map // device ID -> *sync.Mutex

func (s *Server) chimeURL() (string, string) {
	base := strings.TrimSuffix(s.PublicURL, "/")
	if media.ChimeMP3(s.FFmpeg) != nil {
		return base + media.ChimeMP3Path, "audio/mpeg"
	}

	return base + media.ChimePath, "audio/wav"
}

func (s *Server) announce(id, url, mime, message string, vol *int) {
	lock, _ := announceLocks.LoadOrStore(id, &sync.Mutex{})
	mu := lock.(*sync.Mutex)

	mu.Lock()
	defer mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	log := s.logger().With("device", id, "announce", url)

	st, err := s.Devices.Get(id)
	if err != nil {
		return
	}

	c, err := s.Devices.Client(id)
	if err != nil {
		return
	}

	ep, err := s.Devices.Endpoint(id)
	if err != nil {
		return
	}

	before, err := c.GetNowPlaying()
	if err != nil {
		log.Warn("announcement: cannot read state", "err", err)
		return
	}

	s.Player.Stop(id) // a queue cannot be resumed after the speaker played something else

	var prevVol *int
	if st.Volume != nil {
		v := st.Volume.Level
		prevVol = &v
	}

	if vol != nil {
		if err := c.SetVolume(s.safeVolume(ctx, st, *vol)); err != nil {
			log.Warn("announcement: volume", "err", err)
		}
	}

	if err := devices.PlayUPnP(ctx, ep, url, devices.TrackMeta{Title: message, Mime: mime}, s.timeout()); err != nil {
		log.Warn("announcement failed", "err", err)
		s.restore(ctx, c, before, prevVol, vol != nil)

		return
	}

	// A speaker in standby ignores the volume until it is on; set it again
	// right away, before the clip has buffered.
	if vol != nil {
		_ = c.SetVolume(s.safeVolume(ctx, st, *vol))
	}

	// Wait for the clip to end (at most 90 s).
	time.Sleep(1500 * time.Millisecond)

	end := devices.EndWatch{Stalls: 3}

	for deadline := time.Now().Add(90 * time.Second); time.Now().Before(deadline); time.Sleep(700 * time.Millisecond) {
		np, err := c.GetNowPlaying()
		if err != nil {
			continue
		}

		if np.Source != "UPNP" || end.Ended(np) {
			break
		}

		// Some speakers (ST300) drop a volume set while they wake up.
		if vol != nil {
			want := s.safeVolume(ctx, st, *vol)
			if v, err := c.GetVolume(); err == nil && v.ActualVolume != want {
				_ = c.SetVolume(want)
			}
		}
	}

	s.restore(ctx, c, before, prevVol, vol != nil)
	log.Info("announcement played")
}

type restorer interface {
	SetVolume(int) error
	SendKey(string) error
	SelectSource(string, string) error
	SelectContentItem(*models.ContentItem) error
	GetNowPlaying() (*models.NowPlaying, error)
}

func (s *Server) restore(_ context.Context, c restorer, before *models.NowPlaying, prevVol *int, volChanged bool) {
	switch src := before.Source; {
	case src == "STANDBY":
		if np, err := c.GetNowPlaying(); err == nil && np.Source != "STANDBY" {
			_ = c.SendKey("POWER")
		}
	case src == "AUX" || src == "BLUETOOTH" || src == "PRODUCT":
		_ = c.SelectSource(src, before.SourceAccount)
	case before.ContentItem != nil && before.ContentItem.Location != "":
		_ = c.SelectContentItem(before.ContentItem)
	}

	if volChanged && prevVol != nil {
		_ = c.SetVolume(*prevVol)
	}
}

// AnnounceRequest plays a clip on several speakers at once (doorbell).
type AnnounceRequest struct {
	DeviceIDs []string `json:"device_ids,omitempty"` // empty: every online speaker
	URL       string   `json:"url,omitempty"`
	Volume    *int     `json:"volume,omitempty"`
	Message   string   `json:"message,omitempty"`
}

func (s *Server) announceMany(w http.ResponseWriter, r *http.Request) {
	var req AnnounceRequest
	if !decodeBody(w, r, &req) {
		return
	}

	url, mime, err := s.clipURL(req.URL)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	ids := req.DeviceIDs
	if len(ids) == 0 {
		for _, d := range s.Devices.List() {
			if d.Online {
				ids = append(ids, d.DeviceID)
			}
		}
	}

	started := []string{}

	for _, id := range ids {
		if _, err := s.Devices.Get(id); err != nil {
			continue
		}

		go s.announce(id, url, mime, firstNonEmpty(req.Message, "TouchHub"), req.Volume)

		started = append(started, id)
	}

	s.logger().Info("announcement", "devices", started, "remote", clientAddr(r))
	writeJSON(w, http.StatusAccepted, map[string]any{"devices": started})
}

func (s *Server) clipURL(raw string) (string, string, error) {
	if raw == "" {
		u, m := s.chimeURL()
		return u, m, nil
	}

	if !strings.HasPrefix(raw, "http://") {
		return "", "", errors.New("url must be a plain http:// address (speakers cannot play https)")
	}

	return raw, library.MimeFor(raw), nil
}

// ---- TuneIn ----

// tuneInStation turns a TuneIn location into a TouchHub station.
func (s *Server) tuneInStation(ctx context.Context, location, name string) (store.Station, error) {
	if s.TuneIn == nil {
		return store.Station{}, fmt.Errorf("%w: TuneIn is disabled (media.tunein_disabled)", errBadRequest)
	}

	sid, ok := media.TuneInStationID(location)
	if !ok {
		return store.Station{}, fmt.Errorf("%w: no TuneIn station in %q", errBadRequest, location)
	}

	ts, err := s.TuneIn.Resolve(ctx, sid)
	if err != nil {
		return store.Station{}, err
	}

	return s.Store.UpsertStation(ctx, store.Station{
		Name: firstNonEmpty(ts.Name, name, sid), StreamURL: ts.StreamURL, ImageURL: ts.ImageURL, Codec: ts.Codec, Source: "tunein",
	})
}
