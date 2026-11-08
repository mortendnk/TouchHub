package fakedevice

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

// sshServer simulates the dropbear daemon a SoundTouch starts when
// remote_services is present: root login without password, a tiny shell
// that understands the commands the migration engine uses, and a virtual
// filesystem backed by State.Files.
type sshServer struct {
	ln   net.Listener
	addr string
	dev  *Device
	cfg  *ssh.ServerConfig
	wg   sync.WaitGroup
}

func startSSH(d *Device, listen string) (*sshServer, error) {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}

	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		return nil, err
	}

	cfg := &ssh.ServerConfig{
		PasswordCallback: func(c ssh.ConnMetadata, pw []byte) (*ssh.Permissions, error) {
			if c.User() == "root" && len(pw) == 0 {
				return nil, nil
			}

			return nil, fmt.Errorf("denied")
		},
		NoClientAuth:  true,
		ServerVersion: "SSH-2.0-dropbear_2012.55",
	}
	cfg.AddHostKey(signer)

	ln, err := listenOrDefault(listen)
	if err != nil {
		return nil, err
	}

	s := &sshServer{ln: ln, addr: ln.Addr().String(), dev: d, cfg: cfg}
	s.wg.Add(1)

	go s.accept()

	return s, nil
}

func (s *sshServer) stop() {
	_ = s.ln.Close()
	s.wg.Wait()
}

func (s *sshServer) accept() {
	defer s.wg.Done()

	for {
		c, err := s.ln.Accept()
		if err != nil {
			return
		}

		s.wg.Add(1)

		go func() {
			defer s.wg.Done()
			s.serve(c)
		}()
	}
}

func (s *sshServer) serve(c net.Conn) {
	_ = c.SetDeadline(time.Now().Add(30 * time.Second))

	conn, chans, reqs, err := ssh.NewServerConn(c, s.cfg)
	if err != nil {
		_ = c.Close()
		return
	}
	defer func() { _ = conn.Close() }()

	go ssh.DiscardRequests(reqs)

	for nc := range chans {
		if nc.ChannelType() != "session" {
			_ = nc.Reject(ssh.UnknownChannelType, "only sessions")
			continue
		}

		ch, chReqs, err := nc.Accept()
		if err != nil {
			continue
		}

		go s.session(ch, chReqs)
	}
}

func (s *sshServer) session(ch ssh.Channel, reqs <-chan *ssh.Request) {
	defer ch.Close()

	for req := range reqs {
		if req.Type != "exec" {
			_ = req.Reply(false, nil)
			continue
		}

		var payload struct{ Command string }
		if err := ssh.Unmarshal(req.Payload, &payload); err != nil {
			_ = req.Reply(false, nil)
			return
		}

		_ = req.Reply(true, nil)

		out, code := s.dev.shell(payload.Command, ch)
		_, _ = io.WriteString(ch, out)

		status := make([]byte, 4)
		binary.BigEndian.PutUint32(status, uint32(code))
		_, _ = ch.SendRequest("exit-status", false, status)

		return
	}
}

// shell runs a "&&"-joined command line against the virtual filesystem.
func (d *Device) shell(line string, stdin io.Reader) (string, int) {
	var out strings.Builder

	for _, cmd := range strings.Split(line, "&&") {
		o, code := d.shellOne(strings.TrimSpace(cmd), stdin)
		out.WriteString(o)

		if code != 0 {
			return out.String(), code
		}
	}

	return out.String(), 0
}

func (d *Device) shellOne(cmd string, stdin io.Reader) (string, int) {
	f := strings.Fields(cmd)
	if len(f) == 0 {
		return "", 0
	}

	switch {
	case cmd == "(rw || mount -o remount,rw /)" || cmd == "rw" || cmd == "sync" || f[0] == "echo":
		if f[0] == "echo" {
			return strings.Join(f[1:], " ") + "\n", 0
		}

		return "", 0

	case len(f) == 3 && f[0] == "cat" && f[1] == ">":
		data, err := io.ReadAll(io.LimitReader(stdin, 1<<20))
		if err != nil {
			return err.Error(), 1
		}

		d.mu.Lock()
		d.state.Files[f[2]] = string(data)
		d.mu.Unlock()

		return "", 0

	case len(f) == 2 && f[0] == "cat":
		d.mu.Lock()
		v, ok := d.state.Files[f[1]]
		d.mu.Unlock()

		if !ok {
			return "cat: can't open '" + f[1] + "': No such file or directory\n", 1
		}

		return v, 0

	case len(f) == 3 && f[0] == "test" && f[1] == "-f":
		d.mu.Lock()
		_, ok := d.state.Files[f[2]]
		d.mu.Unlock()

		if ok {
			return "", 0
		}

		return "", 1

	case len(f) == 3 && f[0] == "cp":
		d.mu.Lock()
		defer d.mu.Unlock()

		v, ok := d.state.Files[f[1]]
		if !ok {
			return "cp: can't stat '" + f[1] + "'\n", 1
		}

		d.state.Files[f[2]] = v

		return "", 0

	case len(f) == 2 && f[0] == "touch":
		d.mu.Lock()
		if _, ok := d.state.Files[f[1]]; !ok {
			d.state.Files[f[1]] = ""
		}
		d.mu.Unlock()

		return "", 0

	case len(f) == 3 && f[0] == "rm" && f[1] == "-f":
		d.mu.Lock()
		delete(d.state.Files, f[2])
		d.mu.Unlock()

		return "", 0

	case cmd == "reboot":
		go func() {
			time.Sleep(50 * time.Millisecond)
			d.Reboot()
		}()

		return "", 0
	}

	return "sh: " + f[0] + ": not found\n", 127
}
