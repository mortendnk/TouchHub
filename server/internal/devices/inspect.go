package devices

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/gesellix/bose-soundtouch/pkg/models"

	"github.com/mortendnk/touchhub/server/internal/media"
)

// SourceStatus is one entry of /sources, flattened for display.
type SourceStatus struct {
	Source  string `json:"source"`
	Account string `json:"account,omitempty"`
	Status  string `json:"status"`
	Label   string `json:"label,omitempty"`
}

// PresetSummary is one hardware preset slot.
type PresetSummary struct {
	Slot     int                    `json:"slot"`
	Source   string                 `json:"source"`
	Type     string                 `json:"type,omitempty"`
	Name     string                 `json:"name"`
	Location string                 `json:"location,omitempty"`
	Station  *media.ResolvedStation `json:"station,omitempty"`
	// StationID is set when the preset plays a TouchHub station.
	StationID string `json:"station_id,omitempty"`
}

// Report is the read-only inspection result of one device.
type Report struct {
	Endpoint    Endpoint        `json:"endpoint"`
	DeviceID    string          `json:"device_id"`
	Name        string          `json:"name"`
	Type        string          `json:"type"`
	ModuleType  string          `json:"module_type"`
	Variant     string          `json:"variant"`
	Firmware    string          `json:"firmware"`
	FirmwareOK  bool            `json:"firmware_ok"`
	Serial      string          `json:"serial,omitempty"`
	MACs        []string        `json:"macs,omitempty"`
	IP          string          `json:"ip,omitempty"`
	MargeURL    string          `json:"marge_url"`
	MargeState  MargeState      `json:"marge_state"`
	AccountUUID string          `json:"account_uuid,omitempty"`
	Profile     ModelProfile    `json:"profile"`
	NowPlaying  string          `json:"now_playing"`
	Volume      *int            `json:"volume,omitempty"`
	Muted       bool            `json:"muted"`
	Bass        *int            `json:"bass,omitempty"`
	Zone        string          `json:"zone,omitempty"`
	Sources     []SourceStatus  `json:"sources"`
	Presets     []PresetSummary `json:"presets"`
	Telnet      bool            `json:"telnet_reachable"`
	SSH         bool            `json:"ssh_open"`
	Errors      []string        `json:"errors,omitempty"`
	InspectedAt time.Time       `json:"inspected_at"`
}

// InspectOptions tunes Inspect.
type InspectOptions struct {
	Timeout     time.Duration // per HTTP request (default 5s)
	PortTimeout time.Duration // telnet/ssh probe (default 2s)
	OwnBases    []string      // URLs this TouchHub is reachable under
	SkipPorts   bool          // do not probe telnet and ssh
}

// Inspect reads everything a device exposes without changing anything.
// Only /info is mandatory; other failures are collected in Report.Errors.
func Inspect(ctx context.Context, ep Endpoint, opts InspectOptions) (*Report, error) {
	if opts.PortTimeout == 0 {
		opts.PortTimeout = 2 * time.Second
	}

	c := ep.Client(opts.Timeout)

	info, err := c.GetDeviceInfo()
	if err != nil {
		return nil, fmt.Errorf("read /info from %s: %w", ep.HTTPAddr(), err)
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	r := &Report{
		Endpoint:    ep,
		DeviceID:    info.DeviceID,
		Name:        info.Name,
		Type:        info.Type,
		ModuleType:  info.ModuleType,
		Variant:     info.Variant,
		MargeURL:    info.MargeURL,
		MargeState:  ClassifyMarge(info.MargeURL, opts.OwnBases...),
		AccountUUID: info.MargeAccountUUID,
		InspectedAt: time.Now().UTC(),
	}

	for _, comp := range info.Components {
		if comp.ComponentCategory == "SCM" {
			r.Firmware = comp.SoftwareVersion
			r.Serial = comp.SerialNumber
		}
	}

	r.FirmwareOK = FirmwareAtLeast(r.Firmware, MinFirmware)

	for _, n := range info.NetworkInfo {
		r.MACs = append(r.MACs, n.MacAddress)
		if r.IP == "" {
			r.IP = n.IPAddress
		}
	}

	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		caps *models.Capabilities
		srcs *models.Sources
	)

	fail := func(what string, err error) {
		mu.Lock()
		r.Errors = append(r.Errors, what+": "+err.Error())
		mu.Unlock()
	}

	run := func(fn func()) {
		wg.Add(1)

		go func() {
			defer wg.Done()
			fn()
		}()
	}

	run(func() {
		v, err := c.GetCapabilities()
		if err != nil {
			fail("capabilities", err)
			return
		}

		caps = v
	})
	run(func() {
		v, err := c.GetSources()
		if err != nil {
			fail("sources", err)
			return
		}

		srcs = v
	})
	run(func() {
		v, err := c.GetPresets()
		if err != nil {
			fail("presets", err)
			return
		}

		mu.Lock()
		r.Presets = summarizePresets(v)
		mu.Unlock()
	})
	run(func() {
		v, err := c.GetNowPlaying()
		if err != nil {
			fail("now_playing", err)
			return
		}

		mu.Lock()
		r.NowPlaying = describeNowPlaying(v)
		mu.Unlock()
	})
	run(func() {
		v, err := c.GetVolume()
		if err != nil {
			fail("volume", err)
			return
		}

		mu.Lock()
		r.Volume, r.Muted = &v.ActualVolume, v.MuteEnabled
		mu.Unlock()
	})
	run(func() {
		v, err := c.GetBass()
		if err != nil {
			return // products without /bass are normal (ST300)
		}

		mu.Lock()
		r.Bass = &v.ActualBass
		mu.Unlock()
	})
	run(func() {
		z, err := c.GetZone()
		if err != nil {
			fail("zone", err)
			return
		}

		mu.Lock()
		r.Zone = describeZone(z, info.DeviceID)
		mu.Unlock()
	})

	if !opts.SkipPorts {
		run(func() {
			ok := ep.PortOpen(ep.TelnetPort, opts.PortTimeout)
			mu.Lock()
			r.Telnet = ok
			mu.Unlock()
		})
		run(func() {
			ok := ep.PortOpen(ep.SSHPort, opts.PortTimeout)
			mu.Lock()
			r.SSH = ok
			mu.Unlock()
		})
	}

	wg.Wait()

	r.Profile = ProfileFor(info, caps, srcs)

	if srcs != nil {
		for _, s := range srcs.SourceItem {
			r.Sources = append(r.Sources, SourceStatus{
				Source: s.Source, Account: s.SourceAccount, Status: string(s.Status), Label: strings.TrimSpace(s.DisplayName),
			})
		}
	}

	return r, nil
}

func summarizePresets(p *models.Presets) []PresetSummary {
	if p == nil {
		return nil
	}

	out := make([]PresetSummary, 0, len(p.Preset))

	for _, pr := range p.Preset {
		if pr.ContentItem == nil {
			continue
		}

		ci := pr.ContentItem
		s := PresetSummary{Slot: pr.ID, Source: ci.Source, Type: ci.Type, Name: ci.ItemName, Location: ci.Location}

		if st, ok := media.ResolveForeignStation(ci.Location); ok {
			s.Station = &st
			if st.Name != "" {
				s.Name = st.Name
			}

			s.StationID, _ = media.StationIDFromStream(st.StreamURL)
		}

		out = append(out, s)
	}

	return out
}

func describeNowPlaying(np *models.NowPlaying) string {
	if np == nil || np.Source == "STANDBY" {
		return "standby"
	}

	parts := []string{np.Source}

	switch {
	case np.StationName != "":
		parts = append(parts, np.StationName)
	case np.Track != "":
		parts = append(parts, strings.TrimSpace(np.Artist+" - "+np.Track))
	case np.ContentItem != nil && np.ContentItem.ItemName != "":
		parts = append(parts, np.ContentItem.ItemName)
	}

	if np.PlayStatus != "" {
		parts = append(parts, "("+string(np.PlayStatus)+")")
	}

	return strings.Join(parts, " ")
}

func describeZone(z *models.ZoneInfo, self string) string {
	if z == nil || z.Master == "" {
		return ""
	}

	if z.Master == self {
		return fmt.Sprintf("master of %d member(s)", len(z.Members))
	}

	return "member of zone " + z.Master
}
