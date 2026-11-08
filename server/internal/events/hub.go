// Package events is the in-process publish/subscribe hub behind the
// /api/v1/events WebSocket. Slow subscribers lose events instead of
// blocking publishers.
package events

import (
	"sync"
	"time"
)

// Event types.
const (
	TypeDeviceState   = "device.state"   // full state snapshot of one device
	TypeDeviceOnline  = "device.online"  // device came back
	TypeDeviceOffline = "device.offline" // device stopped answering
	TypeDeviceAdded   = "device.added"
	TypeStreamTitle   = "stream.title" // ICY title of a station changed
	TypeGroups        = "groups.changed"
	TypeScenes        = "scenes.changed"
	TypeStations      = "stations.changed"
	TypeMigration     = "migration.finished"
)

// Event is what clients receive, JSON encoded.
type Event struct {
	Type     string    `json:"type"`
	DeviceID string    `json:"device_id,omitempty"`
	Data     any       `json:"data,omitempty"`
	Time     time.Time `json:"time"`
}

// Hub fans events out to subscribers.
type Hub struct {
	mu   sync.Mutex
	subs map[chan Event]struct{}
}

// NewHub returns an empty hub.
func NewHub() *Hub { return &Hub{subs: map[chan Event]struct{}{}} }

// Subscribe returns a buffered channel and a function that unsubscribes.
func (h *Hub) Subscribe() (<-chan Event, func()) {
	ch := make(chan Event, 64)

	h.mu.Lock()
	h.subs[ch] = struct{}{}
	h.mu.Unlock()

	return ch, func() {
		h.mu.Lock()
		if _, ok := h.subs[ch]; ok {
			delete(h.subs, ch)
			close(ch)
		}
		h.mu.Unlock()
	}
}

// Publish sends e to every subscriber without blocking.
func (h *Hub) Publish(e Event) {
	if h == nil {
		return
	}

	if e.Time.IsZero() {
		e.Time = time.Now().UTC()
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	for ch := range h.subs {
		select {
		case ch <- e:
		default: // subscriber too slow; it will resync from REST
		}
	}
}

// Subscribers returns the number of subscribers (tests, metrics).
func (h *Hub) Subscribers() int {
	h.mu.Lock()
	defer h.mu.Unlock()

	return len(h.subs)
}
