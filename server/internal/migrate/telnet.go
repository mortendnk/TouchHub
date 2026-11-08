package migrate

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gesellix/bose-soundtouch/pkg/telnet"
)

// ErrTelnetUnsupported means the shell answered but rejected the command set.
var ErrTelnetUnsupported = errors.New("telnet shell does not support the URL commands")

// telnetSession is one connection to the diagnostic shell. The device
// allows a single session, so every operation opens, works and closes.
type telnetSession struct {
	c   *telnet.Client
	log *strings.Builder
}

// openTelnet connects to the shell. The firmware allows one session and
// closes a new connection while the previous one is still being torn down,
// so a connection that is dropped right away is retried a few times.
func openTelnet(host string, port int, log *strings.Builder) (*telnetSession, error) {
	var lastErr error

	for attempt := 0; attempt < 4; attempt++ {
		if attempt > 0 {
			time.Sleep(700 * time.Millisecond)
		}

		c := telnet.NewClient(host)
		c.Port = port

		if err := c.Dial(); err != nil {
			return nil, err // refused or unreachable: retrying will not help
		}

		banner, err := c.Probe()
		if err != nil {
			_ = c.Close()
			lastErr = err

			continue
		}

		if b := strings.TrimSpace(banner); b != "" {
			fmt.Fprintf(log, "telnet banner: %q\n", b)
		}

		return &telnetSession{c: c, log: log}, nil
	}

	return nil, fmt.Errorf("telnet session busy: %w", lastErr)
}

func (t *telnetSession) close() { _ = t.c.Close() }

// cmd sends one command and logs it with the reply.
func (t *telnetSession) cmd(command string) (string, error) {
	resp, err := t.c.SendCommand(command)
	fmt.Fprintf(t.log, "telnet> %s\n%s\n", command, strings.TrimRight(resp, "\r\n"))

	if err != nil {
		return resp, fmt.Errorf("telnet %q: %w", command, err)
	}

	if isCommandNotFound(resp) {
		return resp, fmt.Errorf("%w: %q", ErrTelnetUnsupported, command)
	}

	return resp, nil
}

func isCommandNotFound(resp string) bool {
	l := strings.ToLower(resp)
	return strings.Contains(l, "command not found") || strings.Contains(l, "unknown command") || strings.Contains(l, "not implemented")
}

// meaningfulLines strips prompts ("->") and blank lines.
func meaningfulLines(resp string) []string {
	var out []string

	for _, raw := range strings.Split(resp, "\n") {
		l := strings.TrimSpace(raw)
		for strings.HasPrefix(l, "->") {
			l = strings.TrimSpace(strings.TrimPrefix(l, "->"))
		}

		if l != "" {
			out = append(out, l)
		}
	}

	return out
}

func isOK(resp string) bool {
	m := meaningfulLines(resp)
	return len(m) == 1 && strings.EqualFold(m[0], "OK")
}

func (t *telnetSession) readURLs() (URLs, error) {
	resp, err := t.cmd("getpdo CurrentSystemConfiguration")
	if err != nil {
		return URLs{}, err
	}

	u, ok := ParseGetpdo(resp)
	if !ok {
		return u, fmt.Errorf("could not parse getpdo reply")
	}

	return u, nil
}

// applyURLs writes all four fields to the runtime layer, then commits them
// with envswitch (which persists the whole runtime layer), then reads back.
// Each reply is validated; the sequence aborts at the first surprise so a
// rejected write never spreads.
func (t *telnetSession) applyURLs(u URLs) error {
	if err := Validate(u); err != nil {
		return err
	}

	for _, f := range urlFields {
		command := "sys configuration " + f.name + " " + f.value(u)

		resp, err := t.cmd(command)
		if err != nil {
			return err
		}

		if !isOK(resp) {
			return fmt.Errorf("device did not confirm %q: %q", command, strings.TrimSpace(resp))
		}
	}

	command := "envswitch boseurls set " + u.Marge + " " + u.SwUpdate

	resp, err := t.cmd(command)
	if err != nil {
		return err
	}

	want := "Setting Bose Server URLs to " + u.Marge + " and " + u.SwUpdate

	m := meaningfulLines(resp)
	if (len(m) != 1 || m[0] != want+" ->") && (len(m) != 2 || m[0] != want || m[1] != "OK") {
		return fmt.Errorf("envswitch not confirmed: %q", strings.TrimSpace(resp))
	}

	got, err := t.readURLs()
	if err != nil {
		return fmt.Errorf("read back: %w", err)
	}

	if got != u {
		return fmt.Errorf("read back mismatch: device has %+v, want %+v", got, u)
	}

	return nil
}

func (t *telnetSession) setAccount(id string) error {
	resp, err := t.cmd("envswitch accountid set " + id)
	if err != nil {
		return err
	}

	if !isOK(resp) {
		return fmt.Errorf("accountid not confirmed: %q", strings.TrimSpace(resp))
	}

	return nil
}

func (t *telnetSession) reboot() error {
	// The device drops the connection while rebooting; a missing reply is
	// expected and not an error.
	t.c.ReadTimeout = 3 * time.Second
	_, _ = t.c.SendCommand("sys reboot")
	fmt.Fprintln(t.log, "telnet> sys reboot")

	return nil
}
