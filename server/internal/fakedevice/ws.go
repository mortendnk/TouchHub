package fakedevice

import (
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// wsHub fans out <updates> messages to all connected gabbo clients.
type wsHub struct {
	mu      sync.Mutex
	clients map[*websocket.Conn]chan string
}

func newWSHub() *wsHub {
	return &wsHub{clients: map[*websocket.Conn]chan string{}}
}

func (h *wsHub) add(c *websocket.Conn) chan string {
	ch := make(chan string, 64)

	h.mu.Lock()
	h.clients[c] = ch
	h.mu.Unlock()

	return ch
}

func (h *wsHub) remove(c *websocket.Conn) {
	h.mu.Lock()
	if ch, ok := h.clients[c]; ok {
		delete(h.clients, c)
		close(ch)
	}
	h.mu.Unlock()
}

func (h *wsHub) broadcast(msg string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	for _, ch := range h.clients {
		select {
		case ch <- msg:
		default: // slow client: drop, like the real device would
		}
	}
}

// closeAll disconnects every client (used on reboot and shutdown).
func (h *wsHub) closeAll() {
	h.mu.Lock()
	conns := make([]*websocket.Conn, 0, len(h.clients))

	for c := range h.clients {
		conns = append(conns, c)
	}
	h.mu.Unlock()

	for _, c := range conns {
		_ = c.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseGoingAway, "reboot"), time.Now().Add(time.Second))
		_ = c.Close()
		h.remove(c)
	}
}

// ClientCount reports connected WebSocket clients.
func (d *Device) ClientCount() int {
	d.hub.mu.Lock()
	defer d.hub.mu.Unlock()

	return len(d.hub.clients)
}

// emit wraps each payload in <updates deviceID="..."> and broadcasts it.
func (d *Device) emit(payloads ...string) {
	for _, p := range payloads {
		d.hub.broadcast(fmt.Sprintf(`<updates deviceID="%s">%s</updates>`, d.cfg.DeviceID, p))
	}
}

// EmitRaw broadcasts a raw message, for tests of unusual events.
func (d *Device) EmitRaw(msg string) { d.hub.broadcast(msg) }

func (d *Device) wsHandler() http.Handler {
	up := websocket.Upgrader{
		Subprotocols: []string{"gabbo"},
		CheckOrigin:  func(*http.Request) bool { return true },
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !websocket.IsWebSocketUpgrade(r) {
			http.Error(w, "websocket only", http.StatusBadRequest)
			return
		}

		if !containsProtocol(websocket.Subprotocols(r), "gabbo") {
			// Real devices refuse connections without the gabbo subprotocol.
			http.Error(w, "subprotocol gabbo required", http.StatusBadRequest)
			return
		}

		conn, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}

		ch := d.hub.add(conn)

		_ = conn.WriteMessage(websocket.TextMessage,
			[]byte(`<SoundTouchSdkInfo serverVersion="4" serverBuild="trunk r42017 v4 epdbuild hepdswbld04" />`))

		// Reader: drain and detect close.
		go func() {
			defer d.hub.remove(conn)

			for {
				if _, _, err := conn.ReadMessage(); err != nil {
					return
				}
			}
		}()

		for msg := range ch {
			_ = conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
			if err := conn.WriteMessage(websocket.TextMessage, []byte(msg)); err != nil {
				break
			}
		}

		_ = conn.Close()
	})
}

func containsProtocol(list []string, want string) bool {
	for _, p := range list {
		if p == want {
			return true
		}
	}

	return false
}
