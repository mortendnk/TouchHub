package migrate

import (
	"bytes"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

// sshSession talks to dropbear on a speaker with remote_services enabled.
// It mirrors the legacy algorithm set of gesellix/bose-soundtouch pkg/ssh
// but takes a port, so it can be tested against the fake device.
type sshSession struct {
	c   *ssh.Client
	log *strings.Builder
}

func sshConfig() *ssh.ClientConfig {
	return &ssh.ClientConfig{
		User: "root",
		Auth: []ssh.AuthMethod{ssh.Password("")},
		// Speakers have no stable host key worth pinning (it changes with
		// every factory reset) and the session never carries secrets.
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), //nolint:gosec // see comment
		Timeout:         10 * time.Second,
		Config: ssh.Config{
			KeyExchanges: []string{
				"curve25519-sha256@libssh.org", "ecdh-sha2-nistp256", "ecdh-sha2-nistp384", "ecdh-sha2-nistp521",
				"diffie-hellman-group14-sha1", "diffie-hellman-group1-sha1",
			},
			Ciphers: []string{"aes128-ctr", "aes192-ctr", "aes256-ctr", "aes128-cbc", "3des-cbc"},
		},
		HostKeyAlgorithms: []string{
			ssh.KeyAlgoED25519, ssh.KeyAlgoECDSA256, ssh.KeyAlgoRSASHA256, ssh.KeyAlgoRSA,
		},
	}
}

func openSSH(host string, port int, log *strings.Builder) (*sshSession, error) {
	c, err := ssh.Dial("tcp", net.JoinHostPort(host, strconv.Itoa(port)), sshConfig())
	if err != nil {
		return nil, err
	}

	return &sshSession{c: c, log: log}, nil
}

func (s *sshSession) close() { _ = s.c.Close() }

// run executes command; stdin may be nil.
func (s *sshSession) run(command string, stdin []byte) (string, error) {
	sess, err := s.c.NewSession()
	if err != nil {
		return "", err
	}
	defer sess.Close()

	if stdin != nil {
		sess.Stdin = bytes.NewReader(stdin)
	}

	out, err := sess.CombinedOutput(command)
	logged := command
	if stdin != nil {
		logged += fmt.Sprintf(" (%d bytes stdin)", len(stdin))
	}

	fmt.Fprintf(s.log, "ssh> %s\n%s", logged, out)

	return string(out), err
}

const rwCmd = "(rw || mount -o remount,rw /)"

func (s *sshSession) readCfg() (string, error) {
	out, err := s.run("cat "+PrivateCfgPath, nil)
	if err != nil {
		return "", fmt.Errorf("read config: %w", err)
	}

	return out, nil
}

// writeCfg keeps a one-time .original copy, writes the new file and reads
// it back.
func (s *sshSession) writeCfg(content string) error {
	if _, err := s.run(rwCmd, nil); err != nil {
		return fmt.Errorf("remount rw: %w", err)
	}

	if _, err := s.run("test -f "+PrivateCfgPath+".original", nil); err != nil {
		if _, err := s.run("cp "+PrivateCfgPath+" "+PrivateCfgPath+".original", nil); err != nil {
			return fmt.Errorf("keep original: %w", err)
		}
	}

	if _, err := s.run("cat > "+PrivateCfgPath, []byte(content)); err != nil {
		return fmt.Errorf("write config: %w", err)
	}

	back, err := s.readCfg()
	if err != nil {
		return err
	}

	if strings.TrimSpace(back) != strings.TrimSpace(content) {
		return fmt.Errorf("config read back differs from what was written")
	}

	_, _ = s.run("sync", nil)

	return nil
}

func (s *sshSession) setPersistentSSH(on bool) error {
	cmd := "rm -f " + RemoteServicesPath
	if on {
		cmd = "touch " + RemoteServicesPath
	}

	_, err := s.run(cmd, nil)

	return err
}

func (s *sshSession) reboot() {
	_, _ = s.run("reboot", nil)
}
