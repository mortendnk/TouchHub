package api

import (
	"net/http"
	"time"

	"github.com/gorilla/websocket"

	"github.com/mortendnk/touchhub/server/internal/events"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 4096,
	// Browsers send Origin; only same-origin pages may use a cookie session.
	// API key clients (apps, scripts) usually send no Origin at all.
	CheckOrigin: sameOrigin,
}

// events streams events as JSON text messages. On connect the client gets
// one device.state event per device, so it never starts from nothing.
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return // Upgrade already answered
	}
	defer func() { _ = conn.Close() }()

	ch, cancel := s.Hub.Subscribe()
	defer cancel()

	// Reader: answer pings, notice when the client goes away.
	gone := make(chan struct{})

	go func() {
		defer close(gone)

		conn.SetReadLimit(4096)

		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()

	send := func(e events.Event) bool {
		_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		return conn.WriteJSON(e) == nil
	}

	for _, st := range s.Devices.List() {
		if !send(events.Event{Type: events.TypeDeviceState, DeviceID: st.DeviceID, Data: st, Time: time.Now().UTC()}) {
			return
		}
	}

	ping := time.NewTicker(30 * time.Second)
	defer ping.Stop()

	for {
		select {
		case <-gone:
			return
		case <-r.Context().Done():
			return
		case e, open := <-ch:
			if !open || !send(e) {
				return
			}
		case <-ping.C:
			_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if conn.WriteMessage(websocket.PingMessage, nil) != nil {
				return
			}
		}
	}
}
