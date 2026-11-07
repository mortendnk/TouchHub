package fakedevice

import (
	"bufio"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"
)

const telnetBanner = "Bose SoundTouch diagnostic shell\r\n->"

// telnetServer simulates the plain-TCP diagnostic shell on port 17000.
// Like the real firmware it accepts exactly one session at a time.
type telnetServer struct {
	ln   net.Listener
	addr string
	dev  *Device

	mu     sync.Mutex
	active bool
	conns  map[net.Conn]struct{}

	wg sync.WaitGroup
}

func startTelnet(d *Device, listen string) (*telnetServer, error) {
	ln, err := listenOrDefault(listen)
	if err != nil {
		return nil, err
	}

	t := &telnetServer{ln: ln, addr: ln.Addr().String(), dev: d, conns: map[net.Conn]struct{}{}}
	t.wg.Add(1)

	go t.accept()

	return t, nil
}

func (t *telnetServer) stop() {
	_ = t.ln.Close()

	t.mu.Lock()
	for c := range t.conns {
		_ = c.Close()
	}
	t.mu.Unlock()

	t.wg.Wait()
}

func (t *telnetServer) accept() {
	defer t.wg.Done()

	for {
		conn, err := t.ln.Accept()
		if err != nil {
			return
		}

		t.mu.Lock()
		busy := t.active

		if !busy {
			t.active = true
			t.conns[conn] = struct{}{}
		}
		t.mu.Unlock()

		if busy {
			// Second session: the real shell closes it without a banner.
			_ = conn.Close()
			continue
		}

		t.wg.Add(1)

		go t.handle(conn)
	}
}

func (t *telnetServer) handle(conn net.Conn) {
	defer t.wg.Done()
	defer func() {
		_ = conn.Close()

		t.mu.Lock()
		t.active = false
		delete(t.conns, conn)
		t.mu.Unlock()
	}()

	write := func(s string) bool {
		_ = conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
		_, err := conn.Write([]byte(s))

		return err == nil
	}

	if !write(telnetBanner) {
		return
	}

	r := bufio.NewReader(conn)

	for {
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Minute))

		line, err := r.ReadString('\n')
		if err != nil {
			return
		}

		cmd := strings.TrimSpace(line)
		resp, reboot := t.dev.telnetCommand(cmd)

		if !write(resp) {
			return
		}

		if reboot {
			// Give the client a moment to read the reply, then drop the
			// session and simulate the power cycle.
			time.Sleep(50 * time.Millisecond)
			go t.dev.Reboot()

			return
		}
	}
}

const notFoundReply = "Command not found\r\n->"

// telnetCommand executes one shell command and returns the reply text and
// whether the device should reboot afterwards.
func (d *Device) telnetCommand(cmd string) (string, bool) {
	if cmd == "" {
		return "->", false
	}

	if d.cfg.Telnet == TelnetUnsupported {
		return notFoundReply, false
	}

	fields := strings.Fields(cmd)

	d.mu.Lock()
	defer d.mu.Unlock()

	switch {
	case cmd == "getpdo CurrentSystemConfiguration":
		u := d.state.Runtime

		return fmt.Sprintf("margeServerUrl {\r\n  text: %q\r\n}\r\nstatsServerUrl {\r\n  text: %q\r\n}\r\n"+
			"swUpdateUrl {\r\n  text: %q\r\n}\r\nbmxRegistryUrl {\r\n  text: %q\r\n}\r\n->OK\r\n",
			u.Marge, u.Stats, u.SwUpdate, u.BMX), false

	case len(fields) == 4 && fields[0] == "sys" && fields[1] == "configuration":
		var rt, ps *string

		switch fields[2] {
		case "margeServerUrl":
			rt, ps = &d.state.Runtime.Marge, &d.state.Persisted.Marge
		case "bmxRegistryUrl":
			rt, ps = &d.state.Runtime.BMX, &d.state.Persisted.BMX
		case "swUpdateUrl":
			rt, ps = &d.state.Runtime.SwUpdate, &d.state.Persisted.SwUpdate
		case "statsServerUrl":
			rt, ps = &d.state.Runtime.Stats, &d.state.Persisted.Stats
		default:
			return "Unknown configuration key\r\n->", false
		}

		*rt, *ps = fields[3], fields[3]

		return "->OK\r\n", false

	case len(fields) == 5 && fields[0] == "envswitch" && fields[1] == "boseurls" && fields[2] == "set":
		d.state.Persisted.Marge, d.state.Persisted.SwUpdate = fields[3], fields[4]

		return fmt.Sprintf("Setting Bose Server URLs to %s and %s\r\n->OK\r\n", fields[3], fields[4]), false

	case len(fields) == 4 && fields[0] == "envswitch" && fields[1] == "accountid" && fields[2] == "set":
		d.state.AccountUUID = fields[3]

		return "->OK\r\n", false

	case cmd == "sys ver":
		return d.profile.Firmware + "\r\n->OK\r\n", false

	case cmd == "sys reboot":
		return "Rebooting...\r\n->OK\r\n", true

	case cmd == "help":
		return "getpdo sys envswitch help\r\n->OK\r\n", false
	}

	return notFoundReply, false
}

// startSSHBanner listens and greets like dropbear, then closes. It only
// exists so probes can detect "SSH port open".
func startSSHBanner(listen string, wg *sync.WaitGroup) (net.Listener, error) {
	ln, err := net.Listen("tcp", listen)
	if err != nil {
		return nil, err
	}

	wg.Add(1)

	go func() {
		defer wg.Done()

		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}

			_ = c.SetWriteDeadline(time.Now().Add(time.Second))
			_, _ = c.Write([]byte("SSH-2.0-dropbear_2012.55\r\n"))
			_ = c.Close()
		}
	}()

	return ln, nil
}
