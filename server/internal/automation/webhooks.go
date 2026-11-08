package automation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"time"

	"github.com/mortendnk/touchhub/server/internal/devices"
	"github.com/mortendnk/touchhub/server/internal/events"
	"github.com/mortendnk/touchhub/server/internal/store"
)

// Outgoing webhooks: TouchHub posts a small JSON document to URLs of the
// owner's choice when something happens on a speaker (Home Assistant,
// Node-RED, ioBroker, ...).

// Webhook event names.
const (
	HookPowerOn       = "power.on"
	HookPowerOff      = "power.off"
	HookSourceChanged = "source.changed"
	HookTrackChanged  = "track.changed"
	HookVolumeChanged = "volume.changed"
	HookOffline       = "device.offline"
	HookOnline        = "device.online"
	HookTest          = "test"
)

// HookEvents lists the events a webhook can subscribe to.
var HookEvents = []string{HookPowerOn, HookPowerOff, HookSourceChanged, HookTrackChanged, HookVolumeChanged, HookOnline, HookOffline}

// Webhook is one target.
type Webhook struct {
	URL    string   `json:"url"`
	Events []string `json:"events"` // empty: all
}

// HookPayload is what the target receives.
type HookPayload struct {
	Event      string              `json:"event"`
	Time       time.Time           `json:"time"`
	DeviceID   string              `json:"device_id,omitempty"`
	Name       string              `json:"name,omitempty"`
	NowPlaying *devices.NowPlaying `json:"now_playing,omitempty"`
	Volume     *int                `json:"volume,omitempty"`
}

const settingWebhooks = "webhooks"

// ErrBadWebhook marks invalid webhook settings.
var ErrBadWebhook = errors.New("invalid webhook")

// LoadWebhooks returns the configured webhooks.
func LoadWebhooks(ctx context.Context, st *store.Store) []Webhook {
	out := []Webhook{}

	if raw, err := st.GetSetting(ctx, settingWebhooks); err == nil && raw != "" {
		_ = json.Unmarshal([]byte(raw), &out)
	}

	return out
}

// SaveWebhooks validates and stores webhooks.
func SaveWebhooks(ctx context.Context, st *store.Store, hooks []Webhook) error {
	for i, h := range hooks {
		u, err := url.Parse(h.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("%w: %q is no http(s) URL", ErrBadWebhook, h.URL)
		}

		for _, e := range h.Events {
			if !slices.Contains(HookEvents, e) {
				return fmt.Errorf("%w: unknown event %q", ErrBadWebhook, e)
			}
		}

		if hooks[i].Events == nil {
			hooks[i].Events = []string{}
		}
	}

	raw, _ := json.Marshal(hooks)

	return st.SetSetting(ctx, settingWebhooks, string(raw))
}

// Notifier watches the event hub and calls the webhooks.
type Notifier struct {
	Store  *store.Store
	Hub    *events.Hub
	Log    *slog.Logger
	Client *http.Client

	mu   sync.Mutex
	last map[string]devices.State
}

func (n *Notifier) client() *http.Client {
	if n.Client != nil {
		return n.Client
	}

	return &http.Client{Timeout: 5 * time.Second}
}

// Run forwards events until ctx ends.
func (n *Notifier) Run(ctx context.Context) {
	ch, cancel := n.Hub.Subscribe()
	defer cancel()

	for {
		select {
		case <-ctx.Done():
			return
		case e, ok := <-ch:
			if !ok {
				return
			}

			for _, p := range n.derive(e) {
				n.Send(ctx, p)
			}
		}
	}
}

// derive turns a hub event into webhook events.
func (n *Notifier) derive(e events.Event) []HookPayload {
	now := time.Now().UTC()

	switch e.Type {
	case events.TypeDeviceOnline, events.TypeDeviceOffline:
		ev := HookOnline
		if e.Type == events.TypeDeviceOffline {
			ev = HookOffline
		}

		return []HookPayload{{Event: ev, Time: now, DeviceID: e.DeviceID}}
	case events.TypeDeviceState:
	default:
		return nil
	}

	st, ok := e.Data.(devices.State)
	if !ok {
		return nil
	}

	n.mu.Lock()
	if n.last == nil {
		n.last = map[string]devices.State{}
	}

	prev, seen := n.last[st.DeviceID]
	n.last[st.DeviceID] = st
	n.mu.Unlock()

	if !seen {
		return nil // first state after start: nothing changed
	}

	base := HookPayload{Time: now, DeviceID: st.DeviceID, Name: st.Name, NowPlaying: st.NowPlaying}
	if st.Volume != nil {
		v := st.Volume.Level
		base.Volume = &v
	}

	var out []HookPayload

	add := func(ev string) {
		p := base
		p.Event = ev
		out = append(out, p)
	}

	wasOff, isOff := standby(prev), standby(st)

	switch {
	case wasOff && !isOff:
		add(HookPowerOn)
	case !wasOff && isOff:
		add(HookPowerOff)
	}

	if !isOff && !wasOff && source(prev) != source(st) {
		add(HookSourceChanged)
	}

	if !isOff && track(prev) != track(st) && source(prev) == source(st) {
		add(HookTrackChanged)
	}

	if prev.Volume != nil && st.Volume != nil && prev.Volume.Level != st.Volume.Level {
		add(HookVolumeChanged)
	}

	return out
}

func standby(s devices.State) bool { return s.NowPlaying == nil || s.NowPlaying.Standby }

func source(s devices.State) string {
	if s.NowPlaying == nil {
		return ""
	}

	return s.NowPlaying.Source + "/" + s.NowPlaying.SourceAccount + "/" + s.NowPlaying.Location
}

func track(s devices.State) string {
	if s.NowPlaying == nil {
		return ""
	}

	np := s.NowPlaying

	return np.Station + "|" + np.Track + "|" + np.Artist + "|" + np.StreamTitle
}

// Send posts p to every webhook subscribed to its event.
func (n *Notifier) Send(ctx context.Context, p HookPayload) int {
	sent := 0

	for _, h := range LoadWebhooks(ctx, n.Store) {
		if p.Event != HookTest && len(h.Events) > 0 && !slices.Contains(h.Events, p.Event) {
			continue
		}

		sent++

		go n.post(h.URL, p)
	}

	return sent
}

func (n *Notifier) post(target string, p HookPayload) {
	body, _ := json.Marshal(p)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "TouchHub")

	resp, err := n.client().Do(req)
	if err != nil {
		if n.Log != nil {
			n.Log.Warn("webhook failed", "url", target, "event", p.Event, "err", err)
		}

		return
	}

	_ = resp.Body.Close()
}
