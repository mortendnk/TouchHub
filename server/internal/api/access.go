package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
)

// Household access: people on the home network may listen and operate the
// speakers without an account; configuration needs the admin. Guests on a
// separate guest network are outside the trusted networks and must log in.

// AccessSettings controls access without login.
type AccessSettings struct {
	Household bool `json:"household"` // allow control without login from trusted networks
	// Networks are the trusted networks (CIDR). Empty means the networks of
	// the server's own interfaces.
	Networks []string `json:"networks"`
}

// AccessState is what GET /system/access answers.
type AccessState struct {
	AccessSettings
	Detected []string `json:"detected"` // the server's own networks
	Active   []string `json:"active"`   // what is in force
}

const settingAccess = "access"

var defaultAccess = AccessSettings{Household: true}

type role int

const (
	roleNone role = iota
	roleHousehold
	roleAdmin
)

func (r role) String() string {
	switch r {
	case roleAdmin:
		return "admin"
	case roleHousehold:
		return "household"
	}

	return ""
}

type ctxKey struct{}

func roleOf(r *http.Request) role {
	v, _ := r.Context().Value(ctxKey{}).(role)
	return v
}

type accessCache struct {
	mu  sync.Mutex
	set *AccessSettings
}

func (s *Server) accessSettings(ctx context.Context) AccessSettings {
	s.access.mu.Lock()
	defer s.access.mu.Unlock()

	if s.access.set != nil {
		return *s.access.set
	}

	a := defaultAccess

	if raw, err := s.Store.GetSetting(ctx, settingAccess); err == nil && raw != "" {
		var stored AccessSettings
		if json.Unmarshal([]byte(raw), &stored) == nil {
			a = stored
		}
	}

	s.access.set = &a

	return a
}

// LocalNetworks lists the IPv4 networks of the server's interfaces
// (private ranges only) plus loopback.
func LocalNetworks() []string {
	out := []string{"127.0.0.0/8"}

	ifaces, err := net.Interfaces()
	if err != nil {
		return out
	}

	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}

		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok || ipn.IP.To4() == nil || !ipn.IP.IsPrivate() {
				continue
			}

			n := &net.IPNet{IP: ipn.IP.Mask(ipn.Mask), Mask: ipn.Mask}
			out = append(out, n.String())
		}
	}

	return out
}

func activeNetworks(a AccessSettings) []string {
	if len(a.Networks) > 0 {
		return a.Networks
	}

	return LocalNetworks()
}

// householdAllowed reports whether r may act without login.
func (s *Server) householdAllowed(r *http.Request) bool {
	a := s.accessSettings(r.Context())
	if !a.Household {
		return false
	}

	// Through a reverse proxy the address is the proxy's, and the original
	// client may sit anywhere (also on the internet): login required.
	if r.Header.Get("X-Forwarded-For") != "" || r.Header.Get("X-Real-IP") != "" || r.Header.Get("Forwarded") != "" {
		return false
	}

	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}

	ip := net.ParseIP(strings.Trim(host, "[]"))
	if ip == nil {
		return false
	}

	for _, cidr := range activeNetworks(a) {
		if _, n, err := net.ParseCIDR(cidr); err == nil && n.Contains(ip) {
			return true
		}
	}

	return false
}

// admin wraps handlers that change configuration.
func (s *Server) admin(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if roleOf(r) != roleAdmin {
			writeError(w, http.StatusForbidden, errAdminOnly)
			return
		}

		h(w, r)
	}
}

var errAdminOnly = errors.New("this needs the admin login")

func (s *Server) getAccess(w http.ResponseWriter, r *http.Request) {
	a := s.accessSettings(r.Context())
	writeJSON(w, http.StatusOK, AccessState{AccessSettings: a, Detected: LocalNetworks(), Active: activeNetworks(a)})
}

func (s *Server) putAccess(w http.ResponseWriter, r *http.Request) {
	var a AccessSettings
	if !decodeBody(w, r, &a) {
		return
	}

	clean := []string{}

	for _, n := range a.Networks {
		n = strings.TrimSpace(n)
		if n == "" {
			continue
		}

		if _, ipn, err := net.ParseCIDR(n); err != nil {
			writeError(w, http.StatusBadRequest, fmt.Errorf("%q is no network in CIDR notation (e.g. 192.168.178.0/24)", n))
			return
		} else if ones, _ := ipn.Mask.Size(); ones == 0 {
			writeError(w, http.StatusBadRequest, errors.New("0.0.0.0/0 would open TouchHub to everybody"))
			return
		}

		clean = append(clean, n)
	}

	a.Networks = clean
	raw, _ := json.Marshal(a)

	if err := s.Store.SetSetting(r.Context(), settingAccess, string(raw)); err != nil {
		writeErr(w, err)
		return
	}

	s.access.mu.Lock()
	s.access.set = &a
	s.access.mu.Unlock()

	s.logger().Info("access changed", "household", a.Household, "networks", a.Networks, "remote", clientAddr(r))
	s.getAccess(w, r)
}
