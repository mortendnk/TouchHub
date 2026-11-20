package devices

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/gesellix/bose-soundtouch/pkg/client"
)

// Settings are the per-speaker options of the former Bose app's speaker
// settings screen. Fields the device does not offer stay nil.
type Settings struct {
	Clock     *ClockSettings     `json:"clock,omitempty"`
	AutoOff   *bool              `json:"auto_off,omitempty"` // standby after inactivity
	AuxName   *string            `json:"aux_name,omitempty"`
	Bluetooth *BluetoothSettings `json:"bluetooth,omitempty"`
	Network   *NetworkSettings   `json:"network,omitempty"`
	// StartVolume is applied when the speaker is switched on outside
	// TouchHub (0 = off). Kept by TouchHub, not on the speaker.
	StartVolume int         `json:"start_volume"`
	Components  []Component `json:"components"`
}

// ClockSettings is the display clock of ST20/ST30 class speakers.
type ClockSettings struct {
	Enabled    bool   `json:"enabled"`
	Format     string `json:"format"` // "12", "24" or "auto"
	Brightness int    `json:"brightness"`
	TimeZone   string `json:"time_zone,omitempty"`
	DeviceTime string `json:"device_time,omitempty"` // speaker's local time, HH:MM
}

// BluetoothSettings describes the speaker's Bluetooth receiver.
type BluetoothSettings struct {
	MAC string `json:"mac,omitempty"`
	// Ready is true when a phone is paired and the source can be selected.
	Ready bool `json:"ready"`
	// Active is true while Bluetooth is the playing source (also during pairing).
	Active bool `json:"active"`
}

// NetworkSettings is the speaker's Wi-Fi connection.
type NetworkSettings struct {
	SSID         string `json:"ssid,omitempty"`
	Signal       string `json:"signal,omitempty"`
	FrequencyMHz int    `json:"frequency_mhz,omitempty"`
	IP           string `json:"ip,omitempty"`
	MAC          string `json:"mac,omitempty"`
	// Wired: the speaker uses its network cable (no SSID on the interface).
	Wired bool `json:"wired,omitempty"`
}

// Component is one firmware component with its version and serial.
type Component struct {
	Category string `json:"category"`
	Version  string `json:"version,omitempty"`
	Serial   string `json:"serial,omitempty"`
}

// ReadSettings reads all settings. Only plain reads: several SoundTouch GET
// endpoints are actions (see docs/DEVICE-NOTES.md), none of them is used.
func ReadSettings(ctx context.Context, ep Endpoint, c *client.Client, st State, timeout time.Duration) Settings {
	out := Settings{Components: []Component{}}

	if st.Profile.Has(FeatureClock) {
		if cd, err := c.GetClockDisplay(); err == nil {
			cs := &ClockSettings{Enabled: cd.Enabled, Format: cd.Format, Brightness: cd.Brightness, TimeZone: cd.TimeZone}
			if ct, err := c.GetClockTime(); err == nil && ct.LocalTime != nil {
				cs.DeviceTime = fmt.Sprintf("%02d:%02d", ct.LocalTime.Hour, ct.LocalTime.Minute)
			}

			out.Clock = cs
		}
	}

	if t, err := c.GetSystemTimeout(); err == nil {
		v := t.PowerSavingEnabled
		out.AutoOff = &v
	}

	sources := st.Sources
	if live, err := c.GetSources(); err == nil {
		sources = sources[:0:0]
		for _, x := range live.SourceItem {
			sources = append(sources, SourceStatus{Source: x.Source, Account: x.SourceAccount, Status: string(x.Status), Label: x.DisplayName})
		}
	}

	for _, s := range sources {
		switch s.Source {
		case "AUX":
			name := s.Label
			out.AuxName = &name
		case "BLUETOOTH":
			if out.Bluetooth == nil {
				out.Bluetooth = &BluetoothSettings{}
			}

			out.Bluetooth.Ready = out.Bluetooth.Ready || s.Status == "READY"
		}
	}

	if out.Bluetooth != nil {
		if bi, err := c.GetBluetoothInfo(); err == nil {
			out.Bluetooth.MAC = bi.BluetoothMACAddress
		}

		out.Bluetooth.Active = st.NowPlaying != nil && st.NowPlaying.Source == "BLUETOOTH"
	}

	var ns struct {
		Devices []struct {
			Interfaces []struct {
				MAC  string `xml:"mac-addr"`
				IP   string `xml:"bindings>ipv4address"`
				SSID string `xml:"ssid"`
				RSSI string `xml:"rssi"`
				Freq int    `xml:"frequencyKHz"`
			} `xml:"interfaces>interface"`
		} `xml:"devices>device"`
	}
	if getXML(ctx, ep, "/netStats", timeout, &ns) == nil {
		for _, d := range ns.Devices {
			for _, i := range d.Interfaces {
				if i.IP == "" {
					continue
				}

				out.Network = &NetworkSettings{SSID: i.SSID, Signal: i.RSSI, FrequencyMHz: i.Freq / 1000, IP: i.IP, MAC: i.MAC, Wired: i.SSID == ""}
			}
		}
	}

	var info struct {
		Components []struct {
			Category string `xml:"componentCategory"`
			Version  string `xml:"softwareVersion"`
			Serial   string `xml:"serialNumber"`
		} `xml:"components>component"`
	}
	if getXML(ctx, ep, "/info", timeout, &info) == nil {
		for _, x := range info.Components {
			v, _, _ := strings.Cut(x.Version, " ")
			serial := x.Serial
			if serial == "n/a" {
				serial = ""
			}

			out.Components = append(out.Components, Component{Category: x.Category, Version: v, Serial: serial})
		}
	}

	return out
}

// Wired reports whether the speaker reaches the network by cable: the
// interface that has an address carries no SSID.
func Wired(ctx context.Context, ep Endpoint, timeout time.Duration) bool {
	var ns struct {
		Devices []struct {
			Interfaces []struct {
				IP   string `xml:"bindings>ipv4address"`
				SSID string `xml:"ssid"`
			} `xml:"interfaces>interface"`
		} `xml:"devices>device"`
	}

	if getXML(ctx, ep, "/netStats", timeout, &ns) != nil {
		return false
	}

	for _, d := range ns.Devices {
		for _, i := range d.Interfaces {
			if i.IP != "" {
				return i.SSID == ""
			}
		}
	}

	return false
}
