package fakedevice

import (
	"fmt"
	"net"
	"os"
	"strconv"

	"github.com/hashicorp/mdns"
)

// announceMDNS registers the fake device as _soundtouch._tcp so discovery
// can be exercised manually on a LAN. Tests do not depend on it because
// multicast is unreliable in CI containers.
func announceMDNS(d *Device) (interface{ Shutdown() error }, error) {
	_, portStr, err := net.SplitHostPort(d.HTTPAddr())
	if err != nil {
		return nil, err
	}

	port, _ := strconv.Atoi(portStr)

	host, _ := os.Hostname()

	var ips []net.IP
	if ip := net.ParseIP(d.cfg.IP); ip != nil && !ip.IsLoopback() {
		ips = []net.IP{ip}
	}

	svc, err := mdns.NewMDNSService(d.cfg.DeviceID, "_soundtouch._tcp", "", host+".", port, ips,
		[]string{"DESCRIPTION=" + d.profile.TypeName, "MAC=" + d.cfg.DeviceID, "MANUFACTURER=Bose Corporation", "MODEL=SoundTouch"})
	if err != nil {
		return nil, fmt.Errorf("mdns service: %w", err)
	}

	return mdns.NewServer(&mdns.Config{Zone: svc})
}
