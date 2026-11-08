package library

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gesellix/bose-soundtouch/pkg/models"

	"github.com/mortendnk/touchhub/server/internal/devices"
)

// LocalID is the source ID of the server folder.
const LocalID = "local"

// Source is one place to browse.
type Source struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Kind        string `json:"kind"` // local or dlna
	Description string `json:"description,omitempty"`
	Writable    bool   `json:"writable"`
}

// Library combines the server folder and the DLNA servers of the LAN.
type Library struct {
	Local *Local
	// Search finds DLNA servers (tests replace it).
	Search func(ctx context.Context) ([]Server, error)

	mu       sync.Mutex
	servers  map[string]Server
	searched time.Time
}

func (l *Library) search(ctx context.Context) ([]Server, error) {
	if l.Search != nil {
		return l.Search(ctx)
	}

	return SearchServers(ctx, 3*time.Second)
}

// Sources lists the folder and the DLNA servers; the network is searched
// when refresh is set or the last search is older than ten minutes.
func (l *Library) Sources(ctx context.Context, refresh bool) []Source {
	l.mu.Lock()
	stale := refresh || time.Since(l.searched) > 10*time.Minute
	l.mu.Unlock()

	if stale {
		found, err := l.search(ctx)
		if err == nil {
			l.mu.Lock()
			l.servers = map[string]Server{}

			for _, s := range found {
				l.servers[s.ID] = s
			}

			l.searched = time.Now()
			l.mu.Unlock()
		}
	}

	out := []Source{{ID: LocalID, Name: "TouchHub", Kind: "local", Writable: true}}

	l.mu.Lock()
	defer l.mu.Unlock()

	var dl []Source
	for _, s := range l.servers {
		dl = append(dl, Source{ID: s.ID, Name: s.Name, Kind: "dlna", Description: s.Description})
	}

	slices.SortFunc(dl, func(a, b Source) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })

	return append(out, dl...)
}

func (l *Library) server(ctx context.Context, id string) (Server, error) {
	l.mu.Lock()
	s, ok := l.servers[id]
	l.mu.Unlock()

	if ok {
		return s, nil
	}

	l.Sources(ctx, true)

	l.mu.Lock()
	defer l.mu.Unlock()

	if s, ok := l.servers[id]; ok {
		return s, nil
	}

	return Server{}, fmt.Errorf("%w: media server %s", ErrNotFound, id)
}

// Browse lists a folder of a source.
func (l *Library) Browse(ctx context.Context, source, id string) ([]Item, error) {
	if source == "" || source == LocalID {
		return l.Local.Browse(id)
	}

	s, err := l.server(ctx, source)
	if err != nil {
		return nil, err
	}

	return s.Browse(ctx, id)
}

// Tracks returns the playable tracks of a folder in order.
func (l *Library) Tracks(ctx context.Context, source, container string) ([]Track, error) {
	items, err := l.Browse(ctx, source, container)
	if err != nil {
		return nil, err
	}

	var out []Track

	for _, it := range items {
		if !it.Container && it.URL != "" {
			out = append(out, Track{Source: source, ID: it.ID, URL: it.URL, Title: it.Title, Artist: it.Artist, Album: it.Album, Mime: it.Mime})
		}
	}

	if len(out) == 0 {
		return nil, errors.New("this folder holds no playable tracks")
	}

	return out, nil
}

// Track is one queue entry.
type Track struct {
	Source string `json:"source"`
	ID     string `json:"id"`
	URL    string `json:"-"`
	Title  string `json:"title"`
	Artist string `json:"artist,omitempty"`
	Album  string `json:"album,omitempty"`
	Mime   string `json:"mime,omitempty"`
}

// QueueState is what clients show.
type QueueState struct {
	Active   bool    `json:"active"`
	Position int     `json:"position"`
	Tracks   []Track `json:"tracks"`
	Shuffle  bool    `json:"shuffle"`
	Repeat   string  `json:"repeat"` // off, all, one
}

// Repeat modes.
const (
	RepeatOff = "off"
	RepeatAll = "all"
	RepeatOne = "one"
)

// Player plays queues on speakers: one track over UPnP, and when the
// speaker reports the track as finished, the next one.
type Player struct {
	Devices *devices.Manager
	Log     *slog.Logger
	Poll    time.Duration // default 2s
	Timeout time.Duration // per UPnP request, default 5s

	mu     sync.Mutex
	queues map[string]*queue
}

type queue struct {
	shuffle  bool
	repeat   string
	original []Track // order before shuffling
	end      devices.EndWatch
	tracks   []Track
	pos      int
	cancel   context.CancelFunc
	started  time.Time
	seen     bool // the current track was reported as playing
}

func (p *Player) log() *slog.Logger {
	if p.Log == nil {
		return slog.Default()
	}

	return p.Log
}

func (p *Player) timeout() time.Duration {
	if p.Timeout == 0 {
		return 5 * time.Second
	}

	return p.Timeout
}

// Play starts tracks[start:] on a speaker, replacing its queue.
func (p *Player) Play(ctx context.Context, deviceID string, tracks []Track, start int) error {
	if start < 0 || start >= len(tracks) {
		start = 0
	}

	p.Stop(deviceID)

	q := &queue{tracks: tracks, pos: start}
	if err := p.playCurrent(ctx, deviceID, q); err != nil {
		return err
	}

	loopCtx, cancel := context.WithCancel(context.Background()) //nolint:contextcheck // outlives the request
	q.cancel = cancel

	p.mu.Lock()
	if p.queues == nil {
		p.queues = map[string]*queue{}
	}

	p.queues[deviceID] = q
	p.mu.Unlock()

	go p.watch(loopCtx, deviceID, q)

	return nil
}

func (p *Player) playCurrent(ctx context.Context, deviceID string, q *queue) error {
	ep, err := p.Devices.Endpoint(deviceID)
	if err != nil {
		return err
	}

	p.mu.Lock()
	t := q.tracks[q.pos]
	q.started, q.seen = time.Now(), false
	q.end = devices.EndWatch{Stalls: 3}
	p.mu.Unlock()

	return devices.PlayUPnP(ctx, ep, t.URL, devices.TrackMeta{Title: t.Title, Artist: t.Artist, Album: t.Album, Mime: t.Mime}, p.timeout())
}

// Skip moves delta tracks (next = 1, previous = -1).
func (p *Player) Skip(ctx context.Context, deviceID string, delta int) error {
	p.mu.Lock()
	q, ok := p.queues[deviceID]
	p.mu.Unlock()

	if !ok {
		return ErrNotFound
	}

	p.mu.Lock()
	next := q.pos + delta
	if next < 0 {
		next = 0
	}

	if next >= len(q.tracks) && q.repeat == RepeatAll {
		next = 0
	}

	if next >= len(q.tracks) {
		p.mu.Unlock()
		p.Stop(deviceID)

		return nil
	}

	q.pos = next
	p.mu.Unlock()

	return p.playCurrent(ctx, deviceID, q)
}

// Stop ends the queue (the speaker keeps whatever it plays).
func (p *Player) Stop(deviceID string) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if q, ok := p.queues[deviceID]; ok {
		q.cancel()
		delete(p.queues, deviceID)
	}
}

// Active reports whether a speaker plays a queue.
func (p *Player) Active(deviceID string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()

	_, ok := p.queues[deviceID]

	return ok
}

// State returns the queue of a speaker.
func (p *Player) State(deviceID string) QueueState {
	p.mu.Lock()
	defer p.mu.Unlock()

	q, ok := p.queues[deviceID]
	if !ok {
		return QueueState{Tracks: []Track{}}
	}

	return QueueState{Active: true, Position: q.pos, Tracks: q.tracks, Shuffle: q.shuffle, Repeat: q.repeatMode()}
}

func (p *Player) watch(ctx context.Context, deviceID string, q *queue) {
	poll := p.Poll
	if poll == 0 {
		poll = 2 * time.Second
	}

	t := time.NewTicker(poll)
	defer t.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}

		c, err := p.Devices.Client(deviceID)
		if err != nil {
			continue
		}

		np, err := c.GetNowPlaying()
		if err != nil {
			continue
		}

		p.mu.Lock()
		cur := q.tracks[q.pos]
		grace := time.Since(q.started) < 8*time.Second
		seen := q.seen
		p.mu.Unlock()

		ours := np.Source == "UPNP" && (np.ContentItem == nil || np.ContentItem.Location == "" || np.ContentItem.Location == cur.URL)

		switch {
		case !ours && !grace:
			// Someone switched the speaker to something else.
			p.log().Info("queue ended: speaker plays something else", "device", deviceID, "source", np.Source)
			p.Stop(deviceID)

			return
		case ours && np.PlayStatus != "STOP_STATE" && !q.endedLocked(p, np):
			if np.PlayStatus == "PLAY_STATE" || np.PlayStatus == "BUFFERING_STATE" {
				p.mu.Lock()
				q.seen = true
				p.mu.Unlock()
			}
		case ours && (seen || !grace):
			step := 1

			p.mu.Lock()
			if q.repeat == RepeatOne {
				step = 0 // the same track again
			}
			p.mu.Unlock()

			if err := p.Skip(ctx, deviceID, step); err != nil {
				p.log().Warn("queue: next track failed", "device", deviceID, "err", err)
			}

			if !p.Active(deviceID) {
				return
			}
		}
	}
}

// endedLocked feeds the end watch under the player lock.
func (q *queue) endedLocked(p *Player, np *models.NowPlaying) bool {
	p.mu.Lock()
	defer p.mu.Unlock()

	return q.end.Ended(np)
}

func (q *queue) repeatMode() string {
	if q.repeat == "" {
		return RepeatOff
	}

	return q.repeat
}

// SetShuffle mixes the tracks after the current one (or restores the
// original order).
func (p *Player) SetShuffle(deviceID string, on bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	q, ok := p.queues[deviceID]
	if !ok {
		return ErrNotFound
	}

	if on == q.shuffle {
		return nil
	}

	cur := q.tracks[q.pos]
	rest := slices.Clone(q.tracks)

	if on {
		q.original = slices.Clone(q.tracks)
		rest = slices.Delete(rest, q.pos, q.pos+1)
		rand.Shuffle(len(rest), func(i, j int) { rest[i], rest[j] = rest[j], rest[i] })
		q.tracks = append([]Track{cur}, rest...)
		q.pos = 0
	} else if q.original != nil {
		q.tracks = q.original
		q.pos = max(0, slices.IndexFunc(q.tracks, func(t Track) bool { return t.ID == cur.ID && t.Source == cur.Source }))
	}

	q.shuffle = on

	return nil
}

// SetRepeat sets off, all or one.
func (p *Player) SetRepeat(deviceID, mode string) error {
	if mode != RepeatOff && mode != RepeatAll && mode != RepeatOne {
		return fmt.Errorf("%w: repeat must be off, all or one", ErrInvalid)
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	q, ok := p.queues[deviceID]
	if !ok {
		return ErrNotFound
	}

	q.repeat = mode

	return nil
}

// Move hands the queue of one speaker over to another, at the same track.
func (p *Player) Move(ctx context.Context, from, to string) error {
	p.mu.Lock()
	q, ok := p.queues[from]
	p.mu.Unlock()

	if !ok {
		return ErrNotFound
	}

	p.mu.Lock()
	tracks, pos, shuffle, repeat := slices.Clone(q.tracks), q.pos, q.shuffle, q.repeat
	p.mu.Unlock()

	p.Stop(from)

	if err := p.Play(ctx, to, tracks, pos); err != nil {
		return err
	}

	p.mu.Lock()
	if nq, ok := p.queues[to]; ok {
		nq.shuffle, nq.repeat = shuffle, repeat
	}
	p.mu.Unlock()

	return nil
}
