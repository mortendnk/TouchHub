package devices

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/gesellix/bose-soundtouch/pkg/client"
	"github.com/gesellix/bose-soundtouch/pkg/models"

	"github.com/mortendnk/touchhub/server/internal/events"
	"github.com/mortendnk/touchhub/server/internal/media"
	"github.com/mortendnk/touchhub/server/internal/safety"
	"github.com/mortendnk/touchhub/server/internal/store"
)

// ErrUnknownDevice is returned for device IDs the manager does not know.
var ErrUnknownDevice = errors.New("unknown device")

// NowPlaying is the normalized now-playing state.
type NowPlaying struct {
	Source        string `json:"source"`
	SourceAccount string `json:"source_account,omitempty"`
	Status        string `json:"status,omitempty"` // PLAY_STATE, PAUSE_STATE, BUFFERING_STATE, STOP_STATE
	Standby       bool   `json:"standby"`
	ItemName      string `json:"item_name,omitempty"`
	Station       string `json:"station,omitempty"`
	Track         string `json:"track,omitempty"`
	Artist        string `json:"artist,omitempty"`
	Album         string `json:"album,omitempty"`
	ArtURL        string `json:"art_url,omitempty"`
	Location      string `json:"location,omitempty"`
	StreamType    string `json:"stream_type,omitempty"`
	Presetable    bool   `json:"presetable"`
	StationID     string `json:"station_id,omitempty"` // TouchHub station being played
	StreamTitle   string `json:"stream_title,omitempty"`
}

// VolumeState is volume and mute.
type VolumeState struct {
	Level int  `json:"level"`
	Muted bool `json:"muted"`
}

// BassState is bass level and range.
type BassState struct {
	Level     int  `json:"level"`
	Min       int  `json:"min"`
	Max       int  `json:"max"`
	Default   int  `json:"default"`
	Available bool `json:"available"`
}

// ZoneMember is one member of a multiroom zone.
type ZoneMember struct {
	DeviceID string `json:"device_id"`
	IP       string `json:"ip,omitempty"`
}

// ZoneState is the device's view of its zone.
type ZoneState struct {
	Role    string       `json:"role"` // standalone, master, member
	Master  string       `json:"master,omitempty"`
	Members []ZoneMember `json:"members,omitempty"`
	// LeaderSilent: the leading speaker only sends (an input like TV or AUX
	// that cannot move) and is turned down to 0; it is not listed as playing.
	LeaderSilent bool `json:"leader_silent,omitempty"`
}

// State is everything clients need to render one device.
type State struct {
	DeviceID   string          `json:"device_id"`
	Name       string          `json:"name"`
	Type       string          `json:"type"`
	Host       string          `json:"host"`
	HTTPPort   int             `json:"http_port"`
	Online     bool            `json:"online"`
	Live       bool            `json:"live"` // WebSocket to the device is connected
	LastSeen   time.Time       `json:"last_seen"`
	Firmware   string          `json:"firmware,omitempty"`
	FirmwareOK bool            `json:"firmware_ok"`
	MargeURL   string          `json:"marge_url,omitempty"`
	MargeState MargeState      `json:"marge_state,omitempty"`
	Profile    ModelProfile    `json:"profile"`
	Sources    []SourceStatus  `json:"sources"`
	NowPlaying *NowPlaying     `json:"now_playing,omitempty"`
	Volume     *VolumeState    `json:"volume,omitempty"`
	Bass       *BassState      `json:"bass,omitempty"`
	Presets    []PresetSummary `json:"presets"`
	Zone       *ZoneState      `json:"zone,omitempty"`
	Pro        *ProState       `json:"pro,omitempty"` // soundbar settings (ST300 and similar)
	Telnet     bool            `json:"telnet_reachable"`
	SSH        bool            `json:"ssh_open"`
}

// Manager tracks known devices: one goroutine and one WebSocket per device,
// periodic discovery, IP change detection and an event per state change.
type Manager struct {
	Store    *store.Store
	Hub      *events.Hub
	Log      *slog.Logger
	OwnBases []string
	Titles   *media.TitleBoard

	Discover         DiscoverOptions
	DiscoverInterval time.Duration // default 60s, negative disables discovery
	PollInterval     time.Duration // state poll without events, default 30s
	InfoInterval     time.Duration // /info, sources and port probe, default 5m
	HTTPTimeout      time.Duration // default 4s
	NoWebSocket      bool          // tests: rely on polling and explicit refreshes
	// Safety turns speakers back down during quiet hours when the owner
	// enabled enforcement (nil: never).
	Safety *safety.Guard
	// StartVolume returns the volume a speaker gets when it is switched on
	// outside TouchHub (button, remote, other app); 0 leaves it alone.
	StartVolume func(ctx context.Context, id string) int
	// NoClockSync stops setting the clock of speakers with a display. The
	// Bose cloud used to do that; without it the clock drifts or stays unset.
	NoClockSync bool

	silentMu sync.Mutex
	silent   map[string]int // silent zone leaders and their level before

	mu      sync.RWMutex
	devs    map[string]*managed
	ctx     context.Context //nolint:containedctx // lifetime of the device goroutines
	started bool
}

type managed struct {
	mu       sync.Mutex
	ep       Endpoint
	state    State
	lastJSON []byte
	infoAt   time.Time
	clockAt  time.Time
	touched  time.Time // last command through TouchHub
	ws       *client.WebSocketClient
	refresh  chan struct{}
	restart  chan struct{}
}

func (m *Manager) log() *slog.Logger {
	if m.Log == nil {
		return slog.Default()
	}

	return m.Log
}

func (m *Manager) timeout() time.Duration {
	if m.HTTPTimeout == 0 {
		return 4 * time.Second
	}

	return m.HTTPTimeout
}

// Start loads the known devices and starts their goroutines and the
// discovery loop. It returns immediately; everything stops with ctx.
func (m *Manager) Start(ctx context.Context) error {
	m.mu.Lock()
	m.ctx = ctx
	m.started = true
	m.mu.Unlock()

	list, err := m.Store.ListDevices(ctx)
	if err != nil {
		return err
	}

	for _, d := range list {
		ep := NewEndpoint(d.Host)
		if d.HTTPPort != 0 {
			ep.HTTPPort = d.HTTPPort
		}

		m.ensure(d.DeviceID, ep, State{
			DeviceID: d.DeviceID, Name: d.Name, Type: d.Type, Host: d.Host, HTTPPort: ep.HTTPPort,
			LastSeen: d.LastSeen, Firmware: d.Firmware, MargeURL: d.MargeURL, MargeState: MargeState(d.MargeState),
			Telnet: d.Telnet, SSH: d.SSH, Profile: ModelProfile{Key: d.Profile},
		})
	}

	interval := m.DiscoverInterval
	if interval == 0 {
		interval = 60 * time.Second
	}

	if interval > 0 {
		go m.discoverLoop(ctx, interval)
	}

	return nil
}

// ensure registers a device (or updates its endpoint) and starts its loop.
func (m *Manager) ensure(id string, ep Endpoint, initial State) *managed {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.devs == nil {
		m.devs = map[string]*managed{} // usable without Start (CLI, tests)
	}

	if md, ok := m.devs[id]; ok {
		md.mu.Lock()
		changed := md.ep.Host != ep.Host || md.ep.HTTPPort != ep.HTTPPort
		if changed {
			m.log().Info("device address changed", "device", id, "old", md.ep.Host, "new", ep.Host)
			md.ep = ep
			md.state.Host, md.state.HTTPPort = ep.Host, ep.HTTPPort
			md.infoAt = time.Time{}
		}
		md.mu.Unlock()

		if changed {
			signal(md.restart)
		}

		return md
	}

	initial.DeviceID, initial.Host, initial.HTTPPort = id, ep.Host, ep.HTTPPort
	if initial.Presets == nil {
		initial.Presets = []PresetSummary{}
	}

	md := &managed{ep: ep, state: initial, refresh: make(chan struct{}, 1), restart: make(chan struct{}, 1)}
	m.devs[id] = md

	if m.started {
		go m.run(m.ctx, id, md)
	}

	return md
}

func signal(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

// Add inspects a host, stores the device and starts tracking it.
func (m *Manager) Add(ctx context.Context, host string) (State, error) {
	ep, err := ParseEndpoint(host)
	if err != nil {
		return State{}, err
	}

	r, err := Inspect(ctx, ep, InspectOptions{Timeout: m.timeout(), OwnBases: m.OwnBases})
	if err != nil {
		return State{}, err
	}

	if err := m.Store.UpsertDevice(ctx, reportToDevice(r)); err != nil {
		return State{}, err
	}

	_, known := m.lookup(r.DeviceID)
	md := m.ensure(r.DeviceID, ep, State{})
	m.applyReport(md, r)

	if !known {
		m.Hub.Publish(events.Event{Type: events.TypeDeviceAdded, DeviceID: r.DeviceID})
	}

	return m.RefreshNow(ctx, r.DeviceID)
}

func reportToDevice(r *Report) store.Device {
	return store.Device{
		DeviceID: r.DeviceID, Name: r.Name, Type: r.Type, Host: r.Endpoint.Host, HTTPPort: r.Endpoint.HTTPPort,
		Firmware: r.Firmware, MargeURL: r.MargeURL, MargeState: string(r.MargeState), Profile: r.Profile.Key,
		Telnet: r.Telnet, SSH: r.SSH, LastSeen: time.Now().UTC(),
	}
}

func (m *Manager) applyReport(md *managed, r *Report) {
	md.mu.Lock()
	defer md.mu.Unlock()

	s := &md.state
	s.Name, s.Type, s.Firmware, s.FirmwareOK = r.Name, r.Type, r.Firmware, r.FirmwareOK
	s.MargeURL, s.MargeState, s.Profile, s.Sources = r.MargeURL, r.MargeState, r.Profile, r.Sources
	s.Telnet, s.SSH = r.Telnet, r.SSH
	md.infoAt = time.Now()
}

func (m *Manager) lookup(id string) (*managed, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	md, ok := m.devs[id]

	return md, ok
}

// List returns the state of every device, sorted by name.
func (m *Manager) List() []State {
	m.mu.RLock()
	all := make([]*managed, 0, len(m.devs))

	for _, md := range m.devs {
		all = append(all, md)
	}
	m.mu.RUnlock()

	out := make([]State, 0, len(all))

	for _, md := range all {
		md.mu.Lock()
		out = append(out, md.state)
		md.mu.Unlock()
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}

		return out[i].DeviceID < out[j].DeviceID
	})

	return out
}

// Get returns one device's state.
func (m *Manager) Get(id string) (State, error) {
	md, ok := m.lookup(id)
	if !ok {
		return State{}, ErrUnknownDevice
	}

	md.mu.Lock()
	defer md.mu.Unlock()

	return md.state, nil
}

// Endpoint returns the current address of a device.
func (m *Manager) Endpoint(id string) (Endpoint, error) {
	md, ok := m.lookup(id)
	if !ok {
		return Endpoint{}, ErrUnknownDevice
	}

	md.mu.Lock()
	defer md.mu.Unlock()

	return md.ep, nil
}

// Client returns an XML API client for a device.
func (m *Manager) Client(id string) (*client.Client, error) {
	ep, err := m.Endpoint(id)
	if err != nil {
		return nil, err
	}

	return ep.Client(m.timeout()), nil
}

// Refresh asks the device goroutine to re-read the state soon.
func (m *Manager) Refresh(id string) {
	if md, ok := m.lookup(id); ok {
		signal(md.refresh)
	}
}

// RefreshNow re-reads the state synchronously and returns it.
func (m *Manager) RefreshNow(ctx context.Context, id string) (State, error) {
	md, ok := m.lookup(id)
	if !ok {
		return State{}, ErrUnknownDevice
	}

	m.refreshState(ctx, id, md)

	md.mu.Lock()
	defer md.mu.Unlock()

	return md.state, nil
}

// Reinspect makes the next refresh re-read /info and /sources, e.g. after a
// change that alters the source list (Bluetooth pairing, AUX name).
func (m *Manager) Reinspect(id string) {
	if md, ok := m.lookup(id); ok {
		md.mu.Lock()
		md.infoAt = time.Time{}
		md.mu.Unlock()
	}
}

// Remove forgets a device (it is rediscovered if it is still around).
func (m *Manager) Remove(ctx context.Context, id string) error {
	m.mu.Lock()
	md, ok := m.devs[id]
	delete(m.devs, id)
	m.mu.Unlock()

	if !ok {
		return ErrUnknownDevice
	}

	md.mu.Lock()
	if md.ws != nil {
		_ = md.ws.Close()
		md.ws = nil
	}
	md.mu.Unlock()

	signal(md.restart)

	return m.Store.DeleteDevice(ctx, id)
}

// run is the per-device loop.
func (m *Manager) run(ctx context.Context, id string, md *managed) {
	poll := m.PollInterval
	if poll == 0 {
		poll = 30 * time.Second
	}

	ticker := time.NewTicker(poll)
	defer ticker.Stop()

	defer func() {
		md.mu.Lock()
		if md.ws != nil {
			_ = md.ws.Close()
			md.ws = nil
		}
		md.mu.Unlock()
	}()

	m.refreshState(ctx, id, md)

	for {
		select {
		case <-ctx.Done():
			return
		case <-md.restart:
			if _, still := m.lookup(id); !still {
				return
			}

			md.mu.Lock()
			if md.ws != nil {
				_ = md.ws.Close()
				md.ws = nil
			}
			md.mu.Unlock()
		case <-md.refresh:
			// Events come in bursts (volume steps, track changes): settle first.
			select {
			case <-time.After(150 * time.Millisecond):
			case <-ctx.Done():
				return
			}

			select {
			case <-md.refresh:
			default:
			}
		case <-ticker.C:
		}

		m.refreshState(ctx, id, md)
	}
}

// refreshState reads the live state and publishes it if it changed.
func (m *Manager) refreshState(ctx context.Context, id string, md *managed) {
	md.mu.Lock()
	ep := md.ep
	needInfo := time.Since(md.infoAt) > m.infoInterval()
	wasOnline := md.state.Online
	wasStandby := md.state.NowPlaying == nil || md.state.NowPlaying.Standby
	md.mu.Unlock()

	c := ep.Client(m.timeout())

	np, err := c.GetNowPlaying()
	if err != nil {
		if wasOnline {
			md.mu.Lock()
			md.state.Online, md.state.Live = false, false
			md.mu.Unlock()
			m.log().Info("device offline", "device", id, "host", ep.Host, "err", err)
			m.Hub.Publish(events.Event{Type: events.TypeDeviceOffline, DeviceID: id})
			m.publishIfChanged(id, md)
		}

		return
	}

	if needInfo {
		if r, err := Inspect(ctx, ep, InspectOptions{Timeout: m.timeout(), OwnBases: m.OwnBases}); err == nil {
			if r.DeviceID != id {
				// Someone else answers at this address now; wait for discovery.
				m.log().Warn("address now belongs to another device", "device", id, "host", ep.Host, "found", r.DeviceID)
				return
			}

			m.applyReport(md, r)
			_ = m.Store.UpsertDevice(ctx, reportToDevice(r))
		}
	}

	next := m.readLive(c, np)

	md.mu.Lock()
	profile := md.state.Profile
	md.mu.Unlock()

	next.Pro = ReadPro(ctx, ep, c, profile, m.timeout())

	if next.Volume != nil {
		if limit, ok := m.Safety.Enforced(ctx, next.Volume.Level); ok {
			if err := c.SetVolume(limit); err == nil {
				m.log().Warn("quiet hours: volume turned down", "device", id, "was", next.Volume.Level, "now", limit)
				next.Volume.Level = limit
			}
		}
	}

	m.syncClock(id, md, c, profile)
	m.applyStartVolume(ctx, id, md, c, wasStandby, next)
	m.checkSilentLeader(id, c, &next)

	md.mu.Lock()
	s := &md.state
	s.Online, s.LastSeen = true, time.Now().UTC()
	s.NowPlaying, s.Volume, s.Bass, s.Zone = next.NowPlaying, next.Volume, next.Bass, next.Zone
	if next.Pro != nil {
		s.Pro = next.Pro
	}

	if next.Presets != nil {
		s.Presets = next.Presets
	}

	if next.Name != "" {
		s.Name = next.Name
	}

	s.Live = md.ws != nil && md.ws.IsConnected()
	md.mu.Unlock()

	if !wasOnline {
		m.Hub.Publish(events.Event{Type: events.TypeDeviceOnline, DeviceID: id})
	}

	if !m.NoWebSocket {
		m.ensureWebSocket(id, md, c)
	}

	m.publishIfChanged(id, md)
}

// syncClock sets the clock of speakers with a display once a day.
func (m *Manager) syncClock(id string, md *managed, c *client.Client, profile ModelProfile) {
	if m.NoClockSync || !profile.Has(FeatureClock) {
		return
	}

	md.mu.Lock()
	due := time.Since(md.clockAt) > 24*time.Hour
	if due {
		md.clockAt = time.Now()
	}
	md.mu.Unlock()

	if !due {
		return
	}

	if err := c.SetClockTimeNow(); err != nil {
		m.log().Debug("clock sync failed", "device", id, "err", err)
		return
	}

	m.log().Debug("clock set", "device", id)
}

func (m *Manager) infoInterval() time.Duration {
	if m.InfoInterval == 0 {
		return 5 * time.Minute
	}

	return m.InfoInterval
}

// readLive fetches the frequently changing parts. Missing parts stay nil.
func (m *Manager) readLive(c *client.Client, np *models.NowPlaying) State {
	var s State

	s.NowPlaying = m.normalizeNowPlaying(np)

	if v, err := c.GetVolume(); err == nil {
		s.Volume = &VolumeState{Level: v.ActualVolume, Muted: v.MuteEnabled}
	}

	if b, err := c.GetBass(); err == nil {
		bs := &BassState{Level: b.ActualBass, Available: true}
		if bc, err := c.GetBassCapabilities(); err == nil {
			bs.Min, bs.Max, bs.Default, bs.Available = bc.BassMin, bc.BassMax, bc.BassDefault, bc.BassAvailable
		}

		s.Bass = bs
	}

	if p, err := c.GetPresets(); err == nil {
		s.Presets = summarizePresets(p)
		if s.Presets == nil {
			s.Presets = []PresetSummary{}
		}
	}

	if z, err := c.GetZone(); err == nil {
		s.Zone = normalizeZone(z, np.DeviceID)
	}

	return s
}

func (m *Manager) normalizeNowPlaying(np *models.NowPlaying) *NowPlaying {
	if np == nil {
		return nil
	}

	out := &NowPlaying{
		Source: np.Source, SourceAccount: np.SourceAccount, Status: string(np.PlayStatus), Standby: np.Source == "STANDBY",
		Station: np.StationName, Track: np.Track, Artist: np.Artist, Album: np.Album, StreamType: np.StreamType,
	}

	if np.Art != nil {
		out.ArtURL = np.Art.URL
	}

	if ci := np.ContentItem; ci != nil {
		out.ItemName, out.Location, out.Presetable = ci.ItemName, ci.Location, ci.IsPresetable

		if st, ok := media.ResolveForeignStation(ci.Location); ok {
			out.StationID, _ = media.StationIDFromStream(st.StreamURL)
			if out.ArtURL == "" {
				out.ArtURL = st.ImageURL
			}
		}

		// A station played over UPnP (speaker without radio source, or
		// moved there) shows the stream address; name it like the station.
		if out.StationID == "" {
			if id, ok := media.StationIDFromStream(ci.Location); ok && m.Store != nil {
				if st, err := m.Store.GetStation(context.Background(), id); err == nil {
					out.StationID, out.Station = id, st.Name
				}
			}
		}
	}

	if out.StationID != "" && m.Titles != nil {
		out.StreamTitle = m.Titles.Title(out.StationID)
	}

	return out
}

func normalizeZone(z *models.ZoneInfo, self string) *ZoneState {
	if z == nil || z.Master == "" {
		return &ZoneState{Role: "standalone"}
	}

	zs := &ZoneState{Master: z.Master, Role: "member"}
	if z.Master == self {
		zs.Role = "master"
	}

	for _, mem := range z.Members {
		zs.Members = append(zs.Members, ZoneMember{DeviceID: mem.DeviceID, IP: mem.IP})
	}

	return zs
}

func (m *Manager) publishIfChanged(id string, md *managed) {
	md.mu.Lock()
	snapshot := md.state
	snapshot.LastSeen = time.Time{} // changes every poll, not worth an event
	raw, _ := json.Marshal(snapshot)
	changed := string(raw) != string(md.lastJSON)
	md.lastJSON = raw
	state := md.state
	md.mu.Unlock()

	if changed {
		m.Hub.Publish(events.Event{Type: events.TypeDeviceState, DeviceID: id, Data: state})
	}
}

// ensureWebSocket connects the gabbo WebSocket once the device is online.
// The library reconnects on its own after that.
func (m *Manager) ensureWebSocket(id string, md *managed, c *client.Client) {
	md.mu.Lock()
	defer md.mu.Unlock()

	if md.ws != nil {
		return
	}

	cfg := client.DefaultWebSocketConfig()
	cfg.Logger = wsLogger{m.log().With("device", id)}
	ws := c.NewWebSocketClient(cfg)
	ws.OnRawMessage(func([]byte, error) { signal(md.refresh) })
	ws.OnTransportState(func(bool, uint64) { signal(md.refresh) })

	if err := ws.Connect(); err != nil {
		m.log().Debug("websocket connect failed", "device", id, "err", err)
		return
	}

	md.ws = ws
}

type wsLogger struct{ l *slog.Logger }

func (w wsLogger) Printf(format string, v ...any) { w.l.Debug(fmt.Sprintf(format, v...)) }

// discoverLoop finds new devices and address changes.
func (m *Manager) discoverLoop(ctx context.Context, interval time.Duration) {
	m.DiscoverNow(ctx)

	t := time.NewTicker(interval)
	defer t.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			m.DiscoverNow(ctx)
		}
	}
}

// DiscoverNow runs one discovery round and returns what it found.
func (m *Manager) DiscoverNow(ctx context.Context) []Found {
	opts := m.Discover
	if !opts.SSDP && !opts.MDNS && !opts.Scan && len(opts.Subnets) == 0 && len(opts.Hosts) == 0 {
		opts.SSDP, opts.MDNS = true, true
	}

	if opts.Timeout == 0 {
		opts.Timeout = 3 * time.Second
	}

	found, errs := Discover(ctx, opts)
	for _, err := range errs {
		m.log().Debug("discovery", "err", err)
	}

	for _, f := range found {
		if md, known := m.lookup(f.DeviceID); known {
			md.mu.Lock()
			moved := md.ep.Host != f.Endpoint.Host || md.ep.HTTPPort != f.Endpoint.HTTPPort
			known, knownPort := md.ep.Host, md.ep.HTTPPort
			md.mu.Unlock()

			// A speaker added by DNS name keeps it while the name still
			// points at the address discovery found.
			if moved && knownPort == f.Endpoint.HTTPPort && nameFor(ctx, known, f.Endpoint.Host) {
				moved = false
			}

			if moved {
				m.ensure(f.DeviceID, f.Endpoint, State{})
				_ = m.Store.UpdateDeviceHost(ctx, f.DeviceID, f.Endpoint.Host, f.Endpoint.HTTPPort)
			}

			continue
		}

		if _, err := m.Add(ctx, f.Endpoint.String()); err != nil {
			m.log().Info("discovered device could not be added", "host", f.Endpoint.Host, "err", err)
		}
	}

	return found
}

// Touch records that TouchHub just controlled the speaker; the start volume
// then stays out of the way (an alarm or scene sets its own volume).
// SetName takes a new name into the state right away; /info, where the
// name comes from, is only read every few minutes.
func (m *Manager) SetName(id, name string) {
	md, ok := m.lookup(id)
	if !ok {
		return
	}

	md.mu.Lock()
	md.state.Name = name
	md.mu.Unlock()

	m.publishIfChanged(id, md)
}

func (m *Manager) Touch(id string) {
	if md, ok := m.lookup(id); ok {
		md.mu.Lock()
		md.touched = time.Now()
		md.mu.Unlock()
	}
}

func (m *Manager) applyStartVolume(ctx context.Context, id string, md *managed, c *client.Client, wasStandby bool, next State) {
	if m.StartVolume == nil || !wasStandby || next.NowPlaying == nil || next.NowPlaying.Standby || next.Volume == nil {
		return
	}

	md.mu.Lock()
	recent := time.Since(md.touched) < 20*time.Second
	md.mu.Unlock()

	if recent {
		return
	}

	want := m.StartVolume(ctx, id)
	if want <= 0 || want == next.Volume.Level {
		return
	}

	if limit, ok := m.Safety.Enforced(ctx, want); ok {
		want = limit
	}

	if err := c.SetVolume(want); err == nil {
		m.log().Info("start volume", "device", id, "was", next.Volume.Level, "now", want)
	}
}

// SilenceLeader marks a zone's leading speaker as only sending: the caller
// turned it down to 0, level is the volume to give back later.
func (m *Manager) SilenceLeader(id string, level int) {
	m.silentMu.Lock()
	defer m.silentMu.Unlock()

	if m.silent == nil {
		m.silent = map[string]int{}
	}

	if _, ok := m.silent[id]; !ok {
		m.silent[id] = level
	}
}

// Unsilence ends the silent state and returns the volume to give back.
func (m *Manager) Unsilence(id string) (int, bool) {
	m.silentMu.Lock()
	defer m.silentMu.Unlock()

	level, ok := m.silent[id]
	delete(m.silent, id)

	return level, ok
}

// Silent reports whether id is a silent zone leader.
func (m *Manager) Silent(id string) bool {
	m.silentMu.Lock()
	defer m.silentMu.Unlock()

	_, ok := m.silent[id]

	return ok
}

// checkSilentLeader marks the zone of a silent leader and gives the volume
// back once the zone has ended (dissolved, standby, other source).
func (m *Manager) checkSilentLeader(id string, c interface{ SetVolume(int) error }, next *State) {
	if !m.Silent(id) {
		return
	}

	if next.Zone != nil && next.Zone.Role == "master" && len(next.Zone.Members) > 0 {
		next.Zone.LeaderSilent = true
		return
	}

	if level, ok := m.Unsilence(id); ok {
		if err := c.SetVolume(level); err == nil && next.Volume != nil {
			next.Volume.Level = level
		}

		m.log().Info("zone ended, volume of the former silent leader restored", "device", id, "level", level)
	}
}

// nameFor reports whether host is a DNS name that resolves to ip.
func nameFor(ctx context.Context, host, ip string) bool {
	if net.ParseIP(host) != nil {
		return false
	}

	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	addrs, err := net.DefaultResolver.LookupHost(ctx, host)

	return err == nil && slices.Contains(addrs, ip)
}
