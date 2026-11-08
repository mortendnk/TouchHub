// Package devices contains the device manager: endpoints, model capability
// profiles, read-only inspection, discovery and (later) the live registry.
package devices

import (
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/gesellix/bose-soundtouch/pkg/client"
)

// Well-known SoundTouch ports.
const (
	PortHTTP   = 8090
	PortWS     = 8080
	PortUPnP   = 8091
	PortTelnet = 17000
	PortSSH    = 22
)

// Endpoint addresses one device. Non-default ports exist so tests can talk
// to fake devices on ephemeral ports.
type Endpoint struct {
	Host       string `json:"host"`
	HTTPPort   int    `json:"http_port"`
	WSPort     int    `json:"ws_port"`
	UPnPPort   int    `json:"upnp_port"`
	TelnetPort int    `json:"telnet_port"`
	SSHPort    int    `json:"ssh_port"`
}

// NewEndpoint returns an endpoint with the standard SoundTouch ports.
func NewEndpoint(host string) Endpoint {
	return Endpoint{Host: host, HTTPPort: PortHTTP, WSPort: PortWS, UPnPPort: PortUPnP, TelnetPort: PortTelnet, SSHPort: PortSSH}
}

// ParseEndpoint accepts "host" or "host:httpPort".
func ParseEndpoint(s string) (Endpoint, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "http://"), "https://")
	s = strings.TrimSuffix(s, "/")

	if s == "" {
		return Endpoint{}, fmt.Errorf("empty device address")
	}

	host, portStr, err := net.SplitHostPort(s)
	if err != nil {
		return NewEndpoint(s), nil //nolint:nilerr // no port present
	}

	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 || port > 65535 {
		return Endpoint{}, fmt.Errorf("invalid port in %q", s)
	}

	ep := NewEndpoint(host)
	ep.HTTPPort = port

	return ep, nil
}

// String is "host" for the default port, else "host:port" (ParseEndpoint
// accepts both).
func (e Endpoint) String() string {
	if e.HTTPPort == 0 || e.HTTPPort == PortHTTP {
		return e.Host
	}

	return e.HTTPAddr()
}

// HTTPAddr is host:port of the XML API.
func (e Endpoint) HTTPAddr() string { return net.JoinHostPort(e.Host, strconv.Itoa(e.HTTPPort)) }

// Addr joins the host with an arbitrary port.
func (e Endpoint) Addr(port int) string { return net.JoinHostPort(e.Host, strconv.Itoa(port)) }

// Client returns a gesellix API client for this endpoint.
func (e Endpoint) Client(timeout time.Duration) *client.Client {
	if timeout == 0 {
		timeout = 5 * time.Second
	}

	return client.NewClient(&client.Config{Host: e.HTTPAddr(), Timeout: timeout, UserAgent: "TouchHub"})
}

// PortOpen reports whether a TCP connection to port succeeds within timeout.
func (e Endpoint) PortOpen(port int, timeout time.Duration) bool {
	if port <= 0 {
		return false
	}

	c, err := net.DialTimeout("tcp", e.Addr(port), timeout)
	if err != nil {
		return false
	}

	_ = c.Close()

	return true
}
