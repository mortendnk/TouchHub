package fakedevice

import "strings"

// SourceDef describes one entry in the simulated /sources list.
type SourceDef struct {
	Source        string
	SourceAccount string
	Status        string // READY or UNAVAILABLE
	IsLocal       bool
	Multiroom     bool
	Label         string
}

// BassCaps mirrors /bassCapabilities.
type BassCaps struct {
	Available bool
	Min       int
	Max       int
	Default   int
}

// Profile is a simulated SoundTouch model. Values are taken from real
// devices where available (ST20 captures in testdata/st20-real) and from
// the community model notes for the others.
type Profile struct {
	Model      string // short key: ST10, ST20, ST30, ST300
	TypeName   string // value of <type> in /info
	ModuleType string
	Variant    string
	Firmware   string
	Bass       BassCaps
	Sources    []SourceDef

	ClockDisplay    bool
	LRStereoCapable bool // ST10 stereo pair
	SpeakerTTS      bool // ST10 /speaker endpoint
	ProductDSP      bool // ST300 /audiodspcontrols, tone and level controls
	ProductHDMI     bool // ST300 /productcechdmicontrol, /producthdmiassignmentcontrols
}

// DefaultFirmware is the last firmware Bose shipped for most models.
const DefaultFirmware = "27.0.6.46330.5043500 epdbuild.trunk.hepdswbld04.2022-08-04T11:20:29"

func commonSources() []SourceDef {
	return []SourceDef{
		{Source: "AUX", SourceAccount: "AUX", Status: "READY", IsLocal: true, Multiroom: true, Label: "AUX IN"},
		{Source: "STORED_MUSIC_MEDIA_RENDERER", SourceAccount: "StoredMusicUserName", Status: "UNAVAILABLE", Multiroom: true, Label: "StoredMusicUserName"},
		{Source: "UPNP", SourceAccount: "UPnPUserName", Status: "UNAVAILABLE", Multiroom: true, Label: "UPnPUserName"},
		{Source: "NOTIFICATION", Status: "UNAVAILABLE", Multiroom: true},
		{Source: "SPOTIFY", SourceAccount: "SpotifyConnectUserName", Status: "UNAVAILABLE", Multiroom: true, Label: "SpotifyConnectUserName"},
		{Source: "LOCAL_INTERNET_RADIO", Status: "READY", Multiroom: true},
		{Source: "TUNEIN", Status: "READY", Multiroom: true},
	}
}

func withBluetoothAndAirPlay(s []SourceDef) []SourceDef {
	return append(s,
		SourceDef{Source: "BLUETOOTH", Status: "UNAVAILABLE", IsLocal: true, Multiroom: true},
		SourceDef{Source: "AIRPLAY", SourceAccount: "AirPlay2DefaultUserName", Status: "UNAVAILABLE", Label: "AirPlay2DefaultUserName"},
	)
}

// Profiles lists all simulated models keyed by Model.
var Profiles = map[string]Profile{
	"ST10": {
		Model: "ST10", TypeName: "SoundTouch 10", ModuleType: "sm2", Variant: "rhino", Firmware: DefaultFirmware,
		Bass:            BassCaps{Available: true, Min: -9, Max: 0},
		Sources:         withBluetoothAndAirPlay(commonSources()),
		LRStereoCapable: true, SpeakerTTS: true,
	},
	"ST20": {
		Model: "ST20", TypeName: "SoundTouch 20", ModuleType: "sm2", Variant: "spotty", Firmware: DefaultFirmware,
		Bass:         BassCaps{Available: true, Min: -9, Max: 0},
		Sources:      withBluetoothAndAirPlay(commonSources()),
		ClockDisplay: true, SpeakerTTS: true, // the real ST20 lists /speaker
	},
	"ST30": {
		// Series I: no Bluetooth, no AirPlay 2. Often found on older firmware.
		Model: "ST30", TypeName: "SoundTouch 30", ModuleType: "scm", Variant: "mojo", Firmware: DefaultFirmware,
		Bass:         BassCaps{Available: true, Min: -9, Max: 0},
		Sources:      commonSources(),
		ClockDisplay: true,
	},
	"ST300": {
		Model: "ST300", TypeName: "SoundTouch 300", ModuleType: "sm2", Variant: "ginger", Firmware: DefaultFirmware,
		Bass: BassCaps{Available: false},
		// Mirrors testdata/st300-real/sources.xml: no AUX, and with the Bose
		// cloud gone neither LOCAL_INTERNET_RADIO nor TUNEIN are listed.
		Sources: []SourceDef{
			{Source: "BLUETOOTH", Status: "UNAVAILABLE", IsLocal: true, Multiroom: true},
			{Source: "AIRPLAY", SourceAccount: "AirPlay2DefaultUserName", Status: "UNAVAILABLE", Label: "AirPlay2DefaultUserName"},
			{Source: "STORED_MUSIC_MEDIA_RENDERER", SourceAccount: "StoredMusicUserName", Status: "UNAVAILABLE", Multiroom: true, Label: "StoredMusicUserName"},
			{Source: "UPNP", SourceAccount: "UPnPUserName", Status: "UNAVAILABLE", Multiroom: true, Label: "UPnPUserName"},
			{Source: "PRODUCT", SourceAccount: "HDMI_1", Status: "UNAVAILABLE", IsLocal: true, Multiroom: true, Label: "HDMI_1"},
			{Source: "PRODUCT", SourceAccount: "TV", Status: "READY", IsLocal: true, Multiroom: true, Label: "TV"},
			{Source: "NOTIFICATION", Status: "UNAVAILABLE", Multiroom: true},
			{Source: "SPOTIFY", SourceAccount: "SpotifyConnectUserName", Status: "UNAVAILABLE", Multiroom: true, Label: "SpotifyConnectUserName"},
		},
		ProductDSP: true, ProductHDMI: true,
	},
}

// LookupProfile returns the profile for a model key (case-insensitive).
func LookupProfile(model string) (Profile, bool) {
	p, ok := Profiles[strings.ToUpper(model)]
	return p, ok
}
