package devices

import (
	"strconv"
	"strings"

	"github.com/gesellix/bose-soundtouch/pkg/models"
)

// Feature is a capability TouchHub can drive on a device.
type Feature string

// Known features.
const (
	FeatureVolume      Feature = "volume"
	FeatureBass        Feature = "bass"
	FeaturePresets     Feature = "presets"
	FeatureZones       Feature = "zones"
	FeatureAUX         Feature = "aux"
	FeatureBluetooth   Feature = "bluetooth"
	FeatureAirPlay     Feature = "airplay"
	FeatureUPnP        Feature = "upnp"
	FeatureClock       Feature = "clock_display"
	FeatureTTS         Feature = "tts"          // ST10 /speaker
	FeatureStereoPair  Feature = "stereo_pair"  // ST10 L/R pair
	FeatureTV          Feature = "tv"           // ST300 PRODUCT/TV
	FeatureHDMI        Feature = "hdmi"         // HDMI assignment
	FeatureCEC         Feature = "cec"          // CEC on/off
	FeatureDSP         Feature = "dsp"          // dialog mode, AV sync
	FeatureToneControl Feature = "tone_control" // product bass/treble
	FeatureLevels      Feature = "levels"       // center/rear speaker levels
)

// ModelProfile classifies a device and lists what it supports.
type ModelProfile struct {
	Key      string    `json:"key"`  // st10, st20, st30, st300, portable, wave, sa, adapter, generic
	Name     string    `json:"name"` // human readable family name
	Features []Feature `json:"features"`
}

// Has reports whether the profile supports f.
func (p ModelProfile) Has(f Feature) bool {
	for _, x := range p.Features {
		if x == f {
			return true
		}
	}

	return false
}

var familyByType = []struct {
	match, key, name string
}{
	{"soundtouch 300", "st300", "SoundTouch 300"},
	{"soundtouch 10", "st10", "SoundTouch 10"},
	{"soundtouch 20", "st20", "SoundTouch 20"},
	{"soundtouch 30", "st30", "SoundTouch 30"},
	{"portable", "portable", "SoundTouch Portable"},
	{"wave", "wave", "Wave SoundTouch"},
	{"sa-4", "sa", "SoundTouch SA-4"},
	{"sa-5", "sa", "SoundTouch SA-5"},
	{"wireless link", "adapter", "SoundTouch Wireless Link adapter"},
	{"adapter", "adapter", "SoundTouch adapter"},
	{"soundbar", "soundbar", "SoundTouch soundbar"},
}

// ProfileFor derives a profile from /info, /capabilities and /sources. Any
// argument may be nil; unknown devices get the generic profile and never an
// error.
func ProfileFor(info *models.DeviceInfo, caps *models.Capabilities, sources *models.Sources) ModelProfile {
	p := ModelProfile{Key: "generic", Name: "SoundTouch device"}

	if info != nil {
		t := strings.ToLower(info.Type)
		for _, f := range familyByType {
			if strings.Contains(t, f.match) {
				p.Key, p.Name = f.key, f.name
				break
			}
		}
	}

	p.Features = []Feature{FeatureVolume, FeaturePresets, FeatureZones, FeatureUPnP}

	if caps != nil {
		if caps.ClockDisplay {
			p.Features = append(p.Features, FeatureClock)
		}

		if caps.LRStereo {
			p.Features = append(p.Features, FeatureStereoPair)
		}

		for _, c := range caps.Capability {
			switch c.Name {
			case "audiodspcontrols":
				p.Features = append(p.Features, FeatureDSP)
			case "audioproducttonecontrols":
				p.Features = append(p.Features, FeatureToneControl)
			case "audioproductlevelcontrols":
				p.Features = append(p.Features, FeatureLevels)
			case "productcechdmicontrol":
				p.Features = append(p.Features, FeatureCEC)
			case "producthdmiassignmentcontrols":
				p.Features = append(p.Features, FeatureHDMI)
			}
		}
	}

	// Announcements (/speaker) need the NOTIFICATION source; the ST30
	// Series I and other "scm" module speakers list it without supporting it.
	if p.Key == "st10" {
		p.add(FeatureTTS)
	}

	if sources != nil {
		for _, s := range sources.SourceItem {
			switch {
			case s.Source == "AUX":
				p.add(FeatureAUX)
			case s.Source == "BLUETOOTH":
				p.add(FeatureBluetooth)
			case s.Source == "NOTIFICATION" && info != nil && info.ModuleType == "sm2":
				p.add(FeatureTTS)
			case s.Source == "AIRPLAY":
				p.add(FeatureAirPlay)
			case s.Source == "PRODUCT" && s.SourceAccount == "TV":
				p.add(FeatureTV)
			}
		}
	}

	// Products with tone controls use those instead of /bass.
	if !p.Has(FeatureToneControl) {
		p.Features = append(p.Features, FeatureBass)
	}

	return p
}

func (p *ModelProfile) add(f Feature) {
	if !p.Has(f) {
		p.Features = append(p.Features, f)
	}
}

// FirmwareVersion extracts the dotted numeric version prefix, for example
// "27.0.6" from "27.0.6.46330.5043500 epdbuild...".
func FirmwareVersion(s string) []int {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, ' '); i >= 0 {
		s = s[:i]
	}

	var out []int

	for _, part := range strings.Split(s, ".") {
		n, err := strconv.Atoi(part)
		if err != nil {
			break
		}

		out = append(out, n)
	}

	return out
}

// MinFirmware is the firmware TouchHub migrations are validated against.
var MinFirmware = []int{27, 0, 6}

// FirmwareAtLeast compares the first len(min) components.
func FirmwareAtLeast(version string, minVersion []int) bool {
	v := FirmwareVersion(version)
	if len(v) == 0 {
		return false
	}

	for i, m := range minVersion {
		got := 0
		if i < len(v) {
			got = v[i]
		}

		if got != m {
			return got > m
		}
	}

	return true
}
