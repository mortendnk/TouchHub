// Package fakedevice simulates a Bose SoundTouch speaker for tests and local
// development. It serves the XML Web API (8090), the gabbo WebSocket event
// channel (8080), a minimal UPnP AVTransport renderer (8091) and the telnet
// diagnostic shell (17000). Every listener binds to an ephemeral port by
// default so many fake devices can run in parallel inside one test binary.
package fakedevice

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// TelnetMode selects how the simulated diagnostic shell on 17000 behaves.
type TelnetMode int

const (
	// TelnetOpen accepts connections and implements the known commands.
	TelnetOpen TelnetMode = iota
	// TelnetClosed does not listen at all (connection refused).
	TelnetClosed
	// TelnetUnsupported accepts connections but rejects every command,
	// like firmware revisions that removed the configuration commands.
	TelnetUnsupported
)

func (m TelnetMode) String() string {
	switch m {
	case TelnetOpen:
		return "open"
	case TelnetClosed:
		return "closed"
	case TelnetUnsupported:
		return "unsupported"
	}

	return "unknown"
}

// ParseTelnetMode converts "open", "closed" or "unsupported".
func ParseTelnetMode(s string) (TelnetMode, error) {
	switch strings.ToLower(s) {
	case "open", "":
		return TelnetOpen, nil
	case "closed":
		return TelnetClosed, nil
	case "unsupported", "unknown":
		return TelnetUnsupported, nil
	}

	return 0, fmt.Errorf("unknown telnet mode %q", s)
}

// CloudURLs are the four fields of SoundTouchSdkPrivateCfg.xml.
type CloudURLs struct {
	Marge    string
	BMX      string
	SwUpdate string
	Stats    string
}

// BoseURLs is the factory configuration of an unmigrated device.
var BoseURLs = CloudURLs{
	Marge:    "https://streaming.bose.com",
	BMX:      "https://content.api.bose.io/bmx/registry/v1/services",
	SwUpdate: "https://worldwide.bose.com/updates/soundtouch",
	Stats:    "https://events.api.bosecm.com",
}

// Config configures a fake device. Zero values pick sensible defaults.
type Config struct {
	Model    string // ST10, ST20, ST30, ST300 (default ST20)
	DeviceID string // 12 hex chars, also the MAC (default derived from model)
	Name     string
	Firmware string // overrides the profile firmware
	IP       string // reported in /info and /networkInfo (default 127.0.0.1)
	Wired    bool   // on its network cable: /netStats shows no SSID

	// Listen addresses. Empty means "127.0.0.1:0" (ephemeral). Set
	// TelnetMode to TelnetClosed to disable the telnet listener.
	HTTPListen   string
	WSListen     string
	UPnPListen   string
	TelnetListen string
	// SSHListen enables an SSH server (root, empty password), simulating a
	// device with remote_services enabled. Empty disables it.
	SSHListen string

	Telnet TelnetMode
	URLs   CloudURLs // initial configuration (default BoseURLs)

	// MDNS announces the device as _soundtouch._tcp on the LAN.
	MDNS bool
}

// Preset is one hardware preset slot.
type Preset struct {
	ID      int
	Content ContentItem
	Created int64
	Updated int64
}

// ContentItem is the simulated content item.
type ContentItem struct {
	Source        string
	Type          string
	Location      string
	SourceAccount string
	ItemName      string
	ContainerArt  string
	IsPresetable  bool
}

// ZoneMember is a slave in a multiroom zone.
type ZoneMember struct {
	DeviceID string
	IP       string
}

// Zone describes the zone this device is master of (or member of).
type Zone struct {
	Master   string
	SenderIP string
	Members  []ZoneMember
}

// DSP is the ST300 audio DSP state.
type DSP struct {
	AudioMode      string
	VideoSyncDelay int
	Bass           int
	Treble         int
	CenterLevel    int
	RearLevel      int
	CECMode        string // e.g. CEC_MODE_ALTERNATE (observed on a real ST300)
	HDMIAssignment string
}

// State is a snapshot of all simulated device state.
type State struct {
	Name        string
	Standby     bool
	Volume      int
	Muted       bool
	Bass        int
	Playing     ContentItem
	PlayStatus  string
	Presets     [6]*Preset
	Zone        *Zone
	Runtime     CloudURLs         // what the firmware currently uses
	EnvLayer    *CloudURLs        // envswitch persistence layer; when set it wins over the XML file at boot
	Files       map[string]string // simulated filesystem reachable over SSH
	USBStick    bool              // a stick with remote_services is plugged in
	AccountUUID string
	Reboots     int
	DSP         DSP
	SpeakerPlay []string // URLs sent to /speaker (ST10)
	AVTransport string   // last SetAVTransportURI
	AVTitle     string   // title from its DIDL metadata
	UPnPPlays   []string // every URL started over UPnP
	Extras      Extras
}

// Extras is the state behind the speaker settings of the former Bose app.
type Extras struct {
	BTPairing     bool   // in Bluetooth pairing mode
	BTPaired      bool   // a phone is paired (BLUETOOTH source READY)
	BTClears      int    // calls of /clearBluetoothPaired
	ClockOn       bool   // display clock enabled
	ClockFormat   string // TIME_FORMAT_24HOUR_ID ...
	Brightness    int
	ClockUTC      int64 // last time set via /clockTime
	PowerSaving   bool  // auto-off
	AuxLabel      string
	Recents       []ContentItem // newest first
	Group         string        // stereo pair XML (ST10)
	WiFiProfiles  []string
	FactoryResets int
}

// Device is a running fake SoundTouch speaker.
type Device struct {
	cfg     Config
	profile Profile

	mu    sync.Mutex
	state State

	hub *wsHub

	httpSrv, wsSrv, upnpSrv *http.Server
	listeners               []net.Listener
	telnet                  *telnetServer
	// sshMu guards ssh and serializes Reboot: a "reboot" over SSH runs in
	// its own goroutine and may overlap a reboot triggered by a test.
	sshMu sync.Mutex
	ssh   *sshServer
	mdns  interface{ Shutdown() error }

	usbSSHListen string

	closeOnce sync.Once
	wg        sync.WaitGroup
}

// Start launches a fake device. Callers must Close it.
func Start(cfg Config) (*Device, error) {
	if cfg.Model == "" {
		cfg.Model = "ST20"
	}

	profile, ok := LookupProfile(cfg.Model)
	if !ok {
		return nil, fmt.Errorf("unknown model %q", cfg.Model)
	}

	if cfg.Firmware != "" {
		profile.Firmware = cfg.Firmware
	}

	if cfg.DeviceID == "" {
		cfg.DeviceID = defaultDeviceID(profile.Model)
	}

	cfg.DeviceID = strings.ToUpper(cfg.DeviceID)

	if cfg.Name == "" {
		cfg.Name = "Fake " + profile.TypeName
	}

	if cfg.IP == "" {
		cfg.IP = "127.0.0.1"
	}

	if cfg.URLs == (CloudURLs{}) {
		cfg.URLs = BoseURLs
	}

	d := &Device{
		cfg:     cfg,
		profile: profile,
		hub:     newWSHub(),
		state: State{
			Name:        cfg.Name,
			Standby:     true,
			Volume:      30,
			Playing:     ContentItem{Source: "STANDBY"},
			PlayStatus:  "STOP_STATE",
			Runtime:     cfg.URLs,
			Files:       map[string]string{PrivateCfgPath: RenderPrivateCfg(cfg.URLs)},
			AccountUUID: "",
			Extras:      Extras{ClockFormat: "TIME_FORMAT_24HOUR_ID", Brightness: 70, PowerSaving: true, AuxLabel: "AUX IN"},
			DSP: DSP{
				AudioMode:      "AUDIO_MODE_DIRECT",
				CECMode:        "CEC_MODE_ALTERNATE",
				HDMIAssignment: "HDMI_IN_BUTTON_NONE",
			},
		},
	}

	if err := d.startListeners(); err != nil {
		d.Close()
		return nil, err
	}

	return d, nil
}

func defaultDeviceID(model string) string {
	switch model {
	case "ST10":
		return "0CB2B7100010"
	case "ST30":
		return "0CB2B7300030"
	case "ST300":
		return "0CB2B7300300"
	}

	return "0CB2B7200020"
}

func listenOrDefault(addr string) (net.Listener, error) {
	if addr == "" {
		addr = "127.0.0.1:0"
	}

	return net.Listen("tcp", addr)
}

func (d *Device) startListeners() error {
	serve := func(addr string, h http.Handler) (*http.Server, error) {
		ln, err := listenOrDefault(addr)
		if err != nil {
			return nil, err
		}

		d.listeners = append(d.listeners, ln)
		srv := &http.Server{Handler: h, ReadHeaderTimeout: 5 * time.Second}

		d.wg.Add(1)

		go func() {
			defer d.wg.Done()

			_ = srv.Serve(ln)
		}()

		return srv, nil
	}

	var err error

	if d.httpSrv, err = serve(d.cfg.HTTPListen, d.httpHandler()); err != nil {
		return fmt.Errorf("http listener: %w", err)
	}

	if d.wsSrv, err = serve(d.cfg.WSListen, d.wsHandler()); err != nil {
		return fmt.Errorf("ws listener: %w", err)
	}

	if d.upnpSrv, err = serve(d.cfg.UPnPListen, d.upnpHandler()); err != nil {
		return fmt.Errorf("upnp listener: %w", err)
	}

	if d.cfg.Telnet != TelnetClosed {
		if d.telnet, err = startTelnet(d, d.cfg.TelnetListen); err != nil {
			return fmt.Errorf("telnet listener: %w", err)
		}
	}

	if d.cfg.SSHListen != "" {
		if d.ssh, err = startSSH(d, d.cfg.SSHListen); err != nil {
			return fmt.Errorf("ssh listener: %w", err)
		}
	}

	if d.cfg.MDNS {
		if d.mdns, err = announceMDNS(d); err != nil {
			return fmt.Errorf("mdns: %w", err)
		}
	}

	return nil
}

// Close stops all listeners.
func (d *Device) Close() {
	d.closeOnce.Do(func() {
		if d.mdns != nil {
			_ = d.mdns.Shutdown()
		}

		d.hub.closeAll()

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		for _, s := range []*http.Server{d.httpSrv, d.wsSrv, d.upnpSrv} {
			if s != nil {
				_ = s.Shutdown(ctx)
			}
		}

		if d.telnet != nil {
			d.telnet.stop()
		}

		d.sshMu.Lock()
		if d.ssh != nil {
			d.ssh.stop()
		}
		d.sshMu.Unlock()

		d.wg.Wait()
	})
}

func addrOf(ln net.Listener) string {
	if ln == nil {
		return ""
	}

	return ln.Addr().String()
}

// HTTPAddr is host:port of the XML API (8090 equivalent).
func (d *Device) HTTPAddr() string { return addrOf(d.listeners[0]) }

// WSAddr is host:port of the WebSocket channel (8080 equivalent).
func (d *Device) WSAddr() string { return addrOf(d.listeners[1]) }

// UPnPAddr is host:port of the UPnP renderer (8091 equivalent).
func (d *Device) UPnPAddr() string { return addrOf(d.listeners[2]) }

// TelnetAddr is host:port of the diagnostic shell, empty when closed.
func (d *Device) TelnetAddr() string {
	if d.telnet == nil {
		return ""
	}

	return d.telnet.addr
}

// SSHAddr is host:port of the SSH server, empty when disabled.
func (d *Device) SSHAddr() string {
	d.sshMu.Lock()
	defer d.sshMu.Unlock()

	if d.ssh == nil {
		return ""
	}

	return d.ssh.addr
}

// DeviceID returns the configured device ID.
func (d *Device) DeviceID() string { return d.cfg.DeviceID }

// Profile returns the simulated model profile.
func (d *Device) Profile() Profile { return d.profile }

// Snapshot returns a copy of the current state.
func (d *Device) Snapshot() State {
	d.mu.Lock()
	defer d.mu.Unlock()

	s := d.state
	if s.Zone != nil {
		z := *s.Zone
		z.Members = append([]ZoneMember(nil), s.Zone.Members...)
		s.Zone = &z
	}

	for i, p := range s.Presets {
		if p != nil {
			cp := *p
			s.Presets[i] = &cp
		}
	}

	s.SpeakerPlay = append([]string(nil), s.SpeakerPlay...)

	s.Files = make(map[string]string, len(d.state.Files))
	for k, v := range d.state.Files {
		s.Files[k] = v
	}

	if s.EnvLayer != nil {
		e := *s.EnvLayer
		s.EnvLayer = &e
	}

	return s
}

// Update mutates state under the lock, for test setup.
func (d *Device) Update(fn func(*State)) {
	d.mu.Lock()
	fn(&d.state)
	d.mu.Unlock()
}

// Reboot simulates a power cycle: the envswitch persistence layer (or, if it
// was never written, SoundTouchSdkPrivateCfg.xml) becomes the runtime
// configuration, WebSocket clients are disconnected and the device comes
// back in standby.
func (d *Device) Reboot() {
	d.sshMu.Lock()
	defer d.sshMu.Unlock()

	d.mu.Lock()
	if d.state.EnvLayer != nil {
		d.state.Runtime = *d.state.EnvLayer
	} else if u, ok := ParsePrivateCfg(d.state.Files[PrivateCfgPath]); ok {
		d.state.Runtime = u
	}
	d.state.Standby = true
	d.state.Playing = ContentItem{Source: "STANDBY"}
	d.state.PlayStatus = "STOP_STATE"
	d.state.Reboots++
	sshWanted := d.state.USBStick || hasKey(d.state.Files, RemoteServicesPath)
	d.mu.Unlock()

	d.hub.closeAll()

	// remote_services on a USB stick or in /mnt/nv starts dropbear at boot.
	switch {
	case sshWanted && d.ssh == nil && d.usbSSHListen != "":
		if s, err := startSSH(d, d.usbSSHListen); err == nil {
			d.ssh = s
		}
	case !sshWanted && d.ssh != nil && d.cfg.SSHListen == "":
		d.ssh.stop()
		d.ssh = nil
	}
}

func hasKey(m map[string]string, k string) bool {
	_, ok := m[k]
	return ok
}

// InsertUSBStick simulates plugging in a stick with remote_services. SSH
// comes up on listen (use "127.0.0.1:0" in tests) after the next Reboot.
func (d *Device) InsertUSBStick(listen string) {
	d.mu.Lock()
	d.state.USBStick = true
	d.usbSSHListen = listen
	d.mu.Unlock()
}

// RemoveUSBStick unplugs the stick; SSH stays off after the next reboot
// unless /mnt/nv/remote_services exists.
func (d *Device) RemoveUSBStick() {
	d.mu.Lock()
	d.state.USBStick = false
	d.mu.Unlock()
}

// ErrNoPreset is returned when selecting an empty preset slot.
var ErrNoPreset = errors.New("preset slot is empty")
