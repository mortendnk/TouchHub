package devices

import (
	"context"
	"net"
	"net/netip"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gesellix/bose-soundtouch/pkg/config"
	"github.com/gesellix/bose-soundtouch/pkg/discovery"
)

// DiscoverOptions controls which discovery mechanisms run.
type DiscoverOptions struct {
	Timeout   time.Duration  // multicast listen window (default 5s)
	SSDP      bool           // UPnP/SSDP M-SEARCH
	MDNS      bool           // _soundtouch._tcp
	Scan      bool           // probe /info on every host of the local /24 networks
	Subnets   []netip.Prefix // explicit prefixes to scan (implies Scan)
	Hosts     []string       // manual addresses ("ip" or "ip:port")
	Interface string         // restrict multicast to this interface
}

// Found is a confirmed device (its /info answered).
type Found struct {
	Endpoint Endpoint `json:"endpoint"`
	DeviceID string   `json:"device_id"`
	Name     string   `json:"name"`
	Type     string   `json:"type"`
	MargeURL string   `json:"marge_url"`
	Methods  []string `json:"methods"`
}

type candidate struct {
	ep     Endpoint
	method string
}

// Discover finds devices with all enabled mechanisms, confirms each via
// /info and deduplicates by device ID. Errors of individual mechanisms are
// returned alongside whatever was found.
func Discover(ctx context.Context, opts DiscoverOptions) ([]Found, []error) {
	if opts.Timeout == 0 {
		opts.Timeout = 5 * time.Second
	}

	var (
		mu    sync.Mutex
		cands []candidate
		errs  []error
		wg    sync.WaitGroup
	)

	addCand := func(c candidate) {
		mu.Lock()
		cands = append(cands, c)
		mu.Unlock()
	}

	addErr := func(err error) {
		mu.Lock()
		errs = append(errs, err)
		mu.Unlock()
	}

	for _, h := range opts.Hosts {
		ep, err := ParseEndpoint(h)
		if err != nil {
			addErr(err)
			continue
		}

		addCand(candidate{ep: ep, method: "manual"})
	}

	if opts.SSDP || opts.MDNS {
		wg.Add(1)

		go func() {
			defer wg.Done()

			cfg := &config.Config{
				DiscoveryTimeout:   opts.Timeout,
				UPnPEnabled:        opts.SSDP,
				MDNSEnabled:        opts.MDNS,
				DiscoveryInterface: opts.Interface,
				HTTPTimeout:        3 * time.Second,
				CacheEnabled:       false,
			}

			svc := discovery.NewUnifiedDiscoveryService(cfg)
			svc.SetMDNSEnabled(opts.MDNS)

			devs, err := svc.DiscoverDevices(ctx)
			if err != nil {
				addErr(err)
			}

			for _, d := range devs {
				ep := NewEndpoint(d.Host)
				if d.Port > 0 {
					ep.HTTPPort = d.Port
				}

				addCand(candidate{ep: ep, method: strings.ToLower(d.DiscoveryMethod)})
			}
		}()
	}

	if opts.Scan || len(opts.Subnets) > 0 {
		wg.Add(1)

		go func() {
			defer wg.Done()

			prefixes := discovery.CandidatePrefixes(opts.Subnets, localIPv4s())

			devs, err := discovery.ScanSubnets(ctx, prefixes, discovery.SubnetScanOptions{})
			if err != nil {
				addErr(err)
			}

			for _, d := range devs {
				ep := NewEndpoint(d.Host)
				if d.Port > 0 {
					ep.HTTPPort = d.Port
				}

				addCand(candidate{ep: ep, method: "scan"})
			}
		}()
	}

	wg.Wait()

	return confirm(ctx, cands), errs
}

// confirm fetches /info for every unique endpoint and merges by device ID.
func confirm(ctx context.Context, cands []candidate) []Found {
	byAddr := map[string]*candidateGroup{}

	var order []string

	for _, c := range cands {
		key := c.ep.HTTPAddr()
		if g, ok := byAddr[key]; ok {
			g.methods = appendUnique(g.methods, c.method)
			continue
		}

		byAddr[key] = &candidateGroup{ep: c.ep, methods: []string{c.method}}
		order = append(order, key)
	}

	var (
		mu    sync.Mutex
		wg    sync.WaitGroup
		found = map[string]*Found{}
	)

	for _, key := range order {
		g := byAddr[key]

		wg.Add(1)

		go func() {
			defer wg.Done()

			if ctx.Err() != nil {
				return
			}

			info, err := g.ep.Client(3 * time.Second).GetDeviceInfo()
			if err != nil || info.DeviceID == "" {
				return
			}

			mu.Lock()
			defer mu.Unlock()

			if f, ok := found[info.DeviceID]; ok {
				for _, m := range g.methods {
					f.Methods = appendUnique(f.Methods, m)
				}

				return
			}

			found[info.DeviceID] = &Found{
				Endpoint: g.ep, DeviceID: info.DeviceID, Name: info.Name, Type: info.Type,
				MargeURL: info.MargeURL, Methods: append([]string(nil), g.methods...),
			}
		}()
	}

	wg.Wait()

	out := make([]Found, 0, len(found))
	for _, f := range found {
		sort.Strings(f.Methods)
		out = append(out, *f)
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}

		return out[i].DeviceID < out[j].DeviceID
	})

	return out
}

type candidateGroup struct {
	ep      Endpoint
	methods []string
}

func appendUnique(list []string, s string) []string {
	for _, x := range list {
		if x == s {
			return list
		}
	}

	return append(list, s)
}

func localIPv4s() []netip.Addr {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}

	var out []netip.Addr

	for _, a := range addrs {
		ipn, ok := a.(*net.IPNet)
		if !ok {
			continue
		}

		if ip, ok := netip.AddrFromSlice(ipn.IP.To4()); ok && ip.IsPrivate() {
			out = append(out, ip)
		}
	}

	return out
}
