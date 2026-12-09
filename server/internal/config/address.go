package config

import (
	"context"
	"net"
	"net/url"
	"slices"
	"strings"
)

// Resolver is the part of net.Resolver the address check needs.
type Resolver interface {
	LookupHost(ctx context.Context, host string) ([]string, error)
	LookupAddr(ctx context.Context, addr string) ([]string, error)
}

// AddressCheck describes the address speakers are given (public_url): an IP
// address that must stay fixed, or a DNS name that follows this server.
type AddressCheck struct {
	PublicURL string `json:"public_url"`
	Host      string `json:"host"`
	// IsName: the host is a DNS name, not an IP address.
	IsName bool `json:"is_name"`
	// Resolves and Local: the name resolves, and to an address of this server.
	Resolves bool     `json:"resolves"`
	Local    bool     `json:"local"`
	Addrs    []string `json:"addrs,omitempty"`
	// Suggestion: a DNS name of this server (from the router's DNS) that
	// resolves back to it, with the URL to use; empty if none is known.
	Suggestion    string `json:"suggestion,omitempty"`
	SuggestionURL string `json:"suggestion_url,omitempty"`
}

// CheckAddress looks at publicURL and, for an IP address, asks the DNS for a
// name of that address that points back at it. localAddrs are this server's
// own addresses (LocalIPv4s when nil).
func CheckAddress(ctx context.Context, r Resolver, publicURL string, localAddrs []string) AddressCheck {
	if localAddrs == nil {
		localAddrs = LocalIPv4s()
	}

	out := AddressCheck{PublicURL: publicURL}

	u, err := url.Parse(publicURL)
	if err != nil {
		return out
	}

	out.Host = u.Hostname()
	port := u.Port()

	if net.ParseIP(out.Host) == nil {
		out.IsName = true

		addrs, err := r.LookupHost(ctx, out.Host)
		if err == nil && len(addrs) > 0 {
			out.Resolves, out.Addrs = true, addrs
			out.Local = slices.ContainsFunc(addrs, func(a string) bool { return slices.Contains(localAddrs, a) })
		}

		return out
	}

	names, err := r.LookupAddr(ctx, out.Host)
	if err != nil {
		return out
	}

	for _, n := range names {
		n = strings.TrimSuffix(n, ".")
		// mDNS names are not resolved by the speakers.
		if n == "" || strings.HasSuffix(n, ".local") || n == "localhost" {
			continue
		}

		if addrs, err := r.LookupHost(ctx, n); err == nil && slices.Contains(addrs, out.Host) {
			out.Suggestion = n
			out.SuggestionURL = "http://" + n
			if port != "" {
				out.SuggestionURL += ":" + port
			}

			break
		}
	}

	return out
}

// LocalIPv4s returns the IPv4 addresses of this machine's up interfaces.
func LocalIPv4s() []string {
	var out []string

	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}

	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 {
			continue
		}

		addrs, _ := iface.Addrs()
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok && ipn.IP.To4() != nil {
				out = append(out, ipn.IP.String())
			}
		}
	}

	return out
}
