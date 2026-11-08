// Command touchhub-fakebox runs a simulated SoundTouch speaker for local
// development and manual testing of TouchHub (see internal/fakedevice).
package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/mortendnk/touchhub/server/internal/fakedevice"
)

func main() {
	var (
		cfg    fakedevice.Config
		telnet string
	)

	flag.StringVar(&cfg.Model, "model", "ST20", "model profile: ST10, ST20, ST30, ST300")
	flag.StringVar(&cfg.Name, "name", "", "device name")
	flag.StringVar(&cfg.DeviceID, "id", "", "device ID (12 hex chars)")
	flag.StringVar(&cfg.Firmware, "firmware", "", "firmware version string")
	flag.StringVar(&cfg.IP, "ip", "", "IP address reported by the device")
	flag.StringVar(&cfg.HTTPListen, "http", "127.0.0.1:8090", "XML API listen address")
	flag.StringVar(&cfg.WSListen, "ws", "127.0.0.1:8080", "WebSocket listen address")
	flag.StringVar(&cfg.UPnPListen, "upnp", "127.0.0.1:8091", "UPnP listen address")
	flag.StringVar(&cfg.TelnetListen, "telnet", "127.0.0.1:17000", "telnet listen address")
	flag.StringVar(&telnet, "telnet-mode", "open", "telnet behaviour: open, closed, unsupported")
	flag.StringVar(&cfg.SSHListen, "ssh", "", "SSH banner listen address (empty: SSH closed)")
	flag.StringVar(&cfg.URLs.Marge, "marge", "", "initial marge URL (default Bose)")
	flag.BoolVar(&cfg.MDNS, "mdns", false, "announce via mDNS")
	flag.Parse()

	mode, err := fakedevice.ParseTelnetMode(telnet)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}

	cfg.Telnet = mode

	if cfg.URLs.Marge != "" {
		u := fakedevice.BoseURLs
		u.Marge = cfg.URLs.Marge
		cfg.URLs = u
	}

	d, err := fakedevice.Start(cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "start:", err)
		os.Exit(1)
	}

	fmt.Printf("fake %s %s\n  api    http://%s\n  ws     ws://%s\n  upnp   http://%s\n  telnet %s (%s)\n",
		d.Profile().TypeName, d.DeviceID(), d.HTTPAddr(), d.WSAddr(), d.UPnPAddr(), d.TelnetAddr(), mode)

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	<-sig

	d.Close()
}
