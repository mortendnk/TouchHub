package fakedevice

import (
	"bufio"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gesellix/bose-soundtouch/pkg/client"
	"github.com/gesellix/bose-soundtouch/pkg/models"
	"github.com/gorilla/websocket"
	"golang.org/x/crypto/ssh"
)

func start(t *testing.T, cfg Config) *Device {
	t.Helper()

	d, err := Start(cfg)
	if err != nil {
		t.Fatalf("start fake device: %v", err)
	}

	t.Cleanup(d.Close)

	return d
}

func apiClient(d *Device) *client.Client {
	return client.NewClient(&client.Config{Host: d.HTTPAddr(), Timeout: 3 * time.Second})
}

func TestProfilesServeInfo(t *testing.T) {
	tests := []struct {
		model, typeName, module string
		dsp                     bool
	}{
		{"ST10", "SoundTouch 10", "sm2", false},
		{"ST20", "SoundTouch 20", "sm2", false},
		{"ST30", "SoundTouch 30", "scm", false},
		{"ST300", "SoundTouch 300", "sm2", true},
	}

	for _, tt := range tests {
		t.Run(tt.model, func(t *testing.T) {
			d := start(t, Config{Model: tt.model})
			c := apiClient(d)

			info, err := c.GetDeviceInfo()
			if err != nil {
				t.Fatalf("GetDeviceInfo: %v", err)
			}

			if info.Type != tt.typeName || info.ModuleType != tt.module || info.DeviceID != d.DeviceID() {
				t.Errorf("info = %+v", info)
			}

			if info.MargeURL != BoseURLs.Marge {
				t.Errorf("margeURL = %q", info.MargeURL)
			}

			if _, err := c.GetCapabilities(); err != nil {
				t.Errorf("GetCapabilities: %v", err)
			}

			if _, err := c.GetSources(); err != nil {
				t.Errorf("GetSources: %v", err)
			}

			resp, err := http.Get("http://" + d.HTTPAddr() + "/audiodspcontrols")
			if err != nil {
				t.Fatal(err)
			}
			_ = resp.Body.Close()

			if got := resp.StatusCode == http.StatusOK; got != tt.dsp {
				t.Errorf("audiodspcontrols status %d, want dsp=%v", resp.StatusCode, tt.dsp)
			}
		})
	}
}

func TestUnknownModel(t *testing.T) {
	if _, err := Start(Config{Model: "ST99"}); err == nil {
		t.Fatal("expected error for unknown model")
	}
}

func TestVolumeEmitsWebSocketEvent(t *testing.T) {
	d := start(t, Config{})

	dialer := websocket.Dialer{Subprotocols: []string{"gabbo"}}

	ws, _, err := dialer.Dial("ws://"+d.WSAddr()+"/", nil)
	if err != nil {
		t.Fatalf("ws dial: %v", err)
	}
	defer ws.Close()

	_ = ws.SetReadDeadline(time.Now().Add(3 * time.Second))

	_, hello, err := ws.ReadMessage()
	if err != nil || !strings.Contains(string(hello), "SoundTouchSdkInfo") {
		t.Fatalf("hello = %q, %v", hello, err)
	}

	if err := apiClient(d).SetVolume(42); err != nil {
		t.Fatalf("SetVolume: %v", err)
	}

	_, msg, err := ws.ReadMessage()
	if err != nil {
		t.Fatalf("read event: %v", err)
	}

	if !strings.Contains(string(msg), "<volumeUpdated>") || !strings.Contains(string(msg), "<actualvolume>42</actualvolume>") {
		t.Errorf("event = %s", msg)
	}

	v, err := apiClient(d).GetVolume()
	if err != nil || v.ActualVolume != 42 {
		t.Errorf("volume = %+v, %v", v, err)
	}
}

func TestWebSocketRequiresGabbo(t *testing.T) {
	d := start(t, Config{})

	if _, _, err := websocket.DefaultDialer.Dial("ws://"+d.WSAddr()+"/", nil); err == nil {
		t.Fatal("expected handshake failure without gabbo subprotocol")
	}
}

func TestPresetStoreAndPlayViaKey(t *testing.T) {
	d := start(t, Config{})
	c := apiClient(d)

	item := &models.ContentItem{
		Source: "LOCAL_INTERNET_RADIO", Type: "stationurl", Location: "http://hub/stream/1",
		ItemName: "Test FM", IsPresetable: true,
	}
	if err := c.StorePreset(1, item); err != nil {
		t.Fatalf("StorePreset: %v", err)
	}

	presets, err := c.GetPresets()
	if err != nil || len(presets.Preset) != 1 || presets.Preset[0].ContentItem.Location != item.Location {
		t.Fatalf("presets = %+v, %v", presets, err)
	}

	if err := c.SelectPreset(1); err != nil {
		t.Fatalf("SelectPreset: %v", err)
	}

	np, err := c.GetNowPlaying()
	if err != nil || np.Source != "LOCAL_INTERNET_RADIO" || np.PlayStatus != "PLAY_STATE" {
		t.Fatalf("now playing = %+v, %v", np, err)
	}

	if err := c.RemovePreset(1); err != nil {
		t.Fatalf("RemovePreset: %v", err)
	}

	if s := d.Snapshot(); s.Presets[0] != nil {
		t.Error("preset 1 still set")
	}
}

func TestSelectUnknownSourceFails(t *testing.T) {
	d := start(t, Config{Model: "ST30"})

	err := apiClient(d).SelectContentItem(&models.ContentItem{Source: "BLUETOOTH"})
	if err == nil {
		t.Fatal("ST30 Series I has no Bluetooth, expected error")
	}
}

func TestZone(t *testing.T) {
	d := start(t, Config{})
	c := apiClient(d)

	if err := c.CreateZoneWithIPs(d.DeviceID(), map[string]string{"AABBCCDDEEFF": "10.0.0.2"}); err != nil {
		t.Fatalf("CreateZone: %v", err)
	}

	z, err := c.GetZone()
	if err != nil || z.Master != d.DeviceID() || len(z.Members) != 1 {
		t.Fatalf("zone = %+v, %v", z, err)
	}
}

func TestUnknownEndpointReturnsRomPager404(t *testing.T) {
	d := start(t, Config{})

	resp, err := http.Get("http://" + d.HTTPAddr() + "/doesNotExist")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("status = %d", resp.StatusCode)
	}
}

type telnetSession struct {
	conn net.Conn
	r    *bufio.Reader
}

func dialTelnet(t *testing.T, addr string) *telnetSession {
	t.Helper()

	conn, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		t.Fatalf("dial telnet: %v", err)
	}

	t.Cleanup(func() { _ = conn.Close() })

	s := &telnetSession{conn: conn, r: bufio.NewReader(conn)}
	s.readUntilPrompt(t)

	return s
}

// readUntilPrompt reads until the "->" prompt marker (optionally followed by OK).
func (s *telnetSession) readUntilPrompt(t *testing.T) string {
	t.Helper()

	_ = s.conn.SetReadDeadline(time.Now().Add(2 * time.Second))

	var b strings.Builder

	buf := make([]byte, 512)

	for {
		n, err := s.r.Read(buf)
		b.Write(buf[:n])

		out := b.String()
		if strings.HasSuffix(out, "->") || strings.HasSuffix(out, "->OK\r\n") {
			return out
		}

		if err != nil {
			t.Fatalf("telnet read: %v (got %q)", err, out)
		}
	}
}

func (s *telnetSession) cmd(t *testing.T, c string) string {
	t.Helper()

	if _, err := s.conn.Write([]byte(c + "\r\n")); err != nil {
		t.Fatal(err)
	}

	return s.readUntilPrompt(t)
}

func TestTelnetMigrationFlow(t *testing.T) {
	d := start(t, Config{})
	s := dialTelnet(t, d.TelnetAddr())

	base := "http://192.168.178.10:8000"
	for _, c := range []string{
		"sys configuration bmxRegistryUrl " + base + "/bmx/registry/v1/services",
		"sys configuration statsServerUrl " + base,
		"sys configuration margeServerUrl " + base + "/marge",
		"sys configuration swUpdateUrl " + base + "/updates/soundtouch",
	} {
		if out := s.cmd(t, c); !strings.Contains(out, "->OK") {
			t.Fatalf("%s -> %q", c, out)
		}
	}

	out := s.cmd(t, "envswitch boseurls set "+base+"/marge "+base+"/updates/soundtouch")
	if !strings.Contains(out, "Setting Bose Server URLs to "+base+"/marge and "+base+"/updates/soundtouch") {
		t.Fatalf("envswitch -> %q", out)
	}

	out = s.cmd(t, "getpdo CurrentSystemConfiguration")
	if !strings.Contains(out, `text: "`+base+`/marge"`) {
		t.Fatalf("getpdo -> %q", out)
	}

	if out := s.cmd(t, "frobnicate"); !strings.Contains(out, "Command not found") {
		t.Fatalf("unknown -> %q", out)
	}

	s.cmd(t, "sys reboot")

	deadline := time.Now().Add(2 * time.Second)
	for d.Snapshot().Reboots == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}

	info, err := apiClient(d).GetDeviceInfo()
	if err != nil || info.MargeURL != base+"/marge" {
		t.Fatalf("after reboot margeURL = %v, %v", info, err)
	}
}

func TestTelnetSingleSession(t *testing.T) {
	d := start(t, Config{})
	_ = dialTelnet(t, d.TelnetAddr())

	second, err := net.DialTimeout("tcp", d.TelnetAddr(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()

	_ = second.SetReadDeadline(time.Now().Add(time.Second))

	if n, err := second.Read(make([]byte, 64)); err == nil && n > 0 {
		t.Fatal("second session should be closed without banner")
	}
}

func TestTelnetModes(t *testing.T) {
	closed := start(t, Config{Telnet: TelnetClosed})
	if closed.TelnetAddr() != "" {
		t.Fatal("closed mode must not listen")
	}

	unsupported := start(t, Config{Telnet: TelnetUnsupported})
	s := dialTelnet(t, unsupported.TelnetAddr())

	if out := s.cmd(t, "getpdo CurrentSystemConfiguration"); !strings.Contains(out, "Command not found") {
		t.Fatalf("unsupported -> %q", out)
	}
}

func sshRun(t *testing.T, addr, cmd, stdin string) (string, error) {
	t.Helper()

	c, err := ssh.Dial("tcp", addr, &ssh.ClientConfig{
		User: "root", Auth: []ssh.AuthMethod{ssh.Password("")},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), //nolint:gosec // test against fake device
		Timeout:         2 * time.Second,
	})
	if err != nil {
		t.Fatalf("ssh dial: %v", err)
	}
	defer c.Close()

	s, err := c.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	s.Stdin = strings.NewReader(stdin)
	out, err := s.CombinedOutput(cmd)

	return string(out), err
}

func TestSSHConfigEditAndReboot(t *testing.T) {
	d := start(t, Config{SSHListen: "127.0.0.1:0", Telnet: TelnetClosed})

	out, err := sshRun(t, d.SSHAddr(), "cat "+PrivateCfgPath, "")
	if err != nil || !strings.Contains(out, BoseURLs.Marge) {
		t.Fatalf("cat cfg = %q, %v", out, err)
	}

	if _, err := sshRun(t, d.SSHAddr(), "nonsense", ""); err == nil {
		t.Fatal("unknown command must fail")
	}

	newCfg := RenderPrivateCfg(CloudURLs{Marge: "http://hub:8000", BMX: "http://hub:8000/bmx/registry/v1/services", SwUpdate: "http://hub:8000/updates/soundtouch", Stats: "http://hub:8000"})
	if _, err := sshRun(t, d.SSHAddr(), "(rw || mount -o remount,rw /) && cat > "+PrivateCfgPath, newCfg); err != nil {
		t.Fatalf("write cfg: %v", err)
	}

	d.Reboot()

	if s := d.Snapshot(); s.Runtime.Marge != "http://hub:8000" {
		t.Fatalf("runtime after reboot = %+v", s.Runtime)
	}
}

func TestEnvLayerWinsOverXML(t *testing.T) {
	d := start(t, Config{})
	d.Update(func(s *State) {
		layer := CloudURLs{Marge: "http://env", BMX: "http://env", SwUpdate: "http://env", Stats: "http://env"}
		s.EnvLayer = &layer
	})
	d.Reboot()

	if s := d.Snapshot(); s.Runtime.Marge != "http://env" {
		t.Fatalf("runtime = %+v", s.Runtime)
	}
}

func TestUSBStickEnablesSSH(t *testing.T) {
	d := start(t, Config{Telnet: TelnetClosed})
	if d.SSHAddr() != "" {
		t.Fatal("ssh must start closed")
	}

	d.InsertUSBStick("127.0.0.1:0")
	d.Reboot()

	if d.SSHAddr() == "" {
		t.Fatal("ssh should be up after reboot with stick")
	}

	d.RemoveUSBStick()
	d.Reboot()

	if d.SSHAddr() != "" {
		t.Fatal("ssh should be down after reboot without stick and without /mnt/nv/remote_services")
	}
}

func TestUPnPPlay(t *testing.T) {
	d := start(t, Config{})

	soap := func(action, body string) int {
		req, _ := http.NewRequest(http.MethodPost, "http://"+d.UPnPAddr()+"/AVTransport/Control", strings.NewReader(
			`<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>`+body+`</s:Body></s:Envelope>`))
		req.Header.Set("SOAPAction", `"urn:schemas-upnp-org:service:AVTransport:1#`+action+`"`)

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()

		return resp.StatusCode
	}

	if code := soap("Play", `<u:Play xmlns:u="urn:schemas-upnp-org:service:AVTransport:1"><InstanceID>0</InstanceID><Speed>1</Speed></u:Play>`); code != 500 {
		t.Fatalf("play without URI = %d", code)
	}

	if code := soap("SetAVTransportURI", `<u:SetAVTransportURI xmlns:u="urn:schemas-upnp-org:service:AVTransport:1"><InstanceID>0</InstanceID><CurrentURI>http://x/a.mp3</CurrentURI><CurrentURIMetaData></CurrentURIMetaData></u:SetAVTransportURI>`); code != 200 {
		t.Fatalf("set uri = %d", code)
	}

	if code := soap("Play", `<u:Play xmlns:u="urn:schemas-upnp-org:service:AVTransport:1"><InstanceID>0</InstanceID><Speed>1</Speed></u:Play>`); code != 200 {
		t.Fatalf("play = %d", code)
	}

	if s := d.Snapshot(); s.Playing.Source != "UPNP" || s.Playing.Location != "http://x/a.mp3" {
		t.Fatalf("state = %+v", s.Playing)
	}
}

func TestST300ProductControls(t *testing.T) {
	d := start(t, Config{Model: "ST300"})
	c := apiClient(d)

	if err := c.SetAudioMode("AUDIO_MODE_DIALOG"); err != nil {
		t.Fatalf("SetAudioMode: %v", err)
	}

	dsp, err := c.GetAudioDSPControls()
	if err != nil || dsp.AudioMode != "AUDIO_MODE_DIALOG" {
		t.Fatalf("dsp = %+v, %v", dsp, err)
	}

	if err := c.SelectContentItem(&models.ContentItem{Source: "PRODUCT", SourceAccount: "TV"}); err != nil {
		t.Fatalf("select TV: %v", err)
	}
}
