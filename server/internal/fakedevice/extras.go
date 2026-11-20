package fakedevice

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Bluetooth, clock display, auto-off, AUX name, recents and network stats.
// Formats follow the captures of the real ST20 and ST300.

func (d *Device) registerExtras(mux *http.ServeMux, get func(string, func() string)) {
	get("/recents", d.recentsXML)
	get("/netStats", d.netStatsXML)
	get("/systemtimeout", func() string {
		return fmt.Sprintf("<systemtimeout><powersaving_enabled>%t</powersaving_enabled></systemtimeout>", d.state.Extras.PowerSaving)
	})
	mux.HandleFunc("POST /systemtimeout", d.postSystemTimeout)
	mux.HandleFunc("POST /nameSource", d.postNameSource)

	if d.hasSource("BLUETOOTH") {
		get("/bluetoothInfo", func() string {
			return `<BluetoothInfo BluetoothMACAddress="` + macColons(d.cfg.DeviceID) + `" />`
		})
		mux.HandleFunc("GET /enterBluetoothPairing", d.getEnterBluetoothPairing)
		mux.HandleFunc("GET /clearBluetoothPaired", d.getClearBluetoothPaired)
	}

	get("/clockDisplay", func() string {
		e := d.state.Extras
		return fmt.Sprintf(`<clockDisplay><clockConfig timezoneInfo="Europe/Berlin" userEnable="%t" timeFormat="%s" userOffsetMinute="0" brightnessLevel="%d" userUtcTime="0" /></clockDisplay>`,
			e.ClockOn, e.ClockFormat, e.Brightness)
	})
	get("/clockTime", func() string {
		t := time.Now().UTC()
		if d.state.Extras.ClockUTC > 0 {
			t = time.Unix(d.state.Extras.ClockUTC, 0).UTC()
		}

		return fmt.Sprintf(`<clockTime utcTime="%d" cueMusic="0" timeFormat="%s" brightness="%d" clockError="0" utcSyncTime="%d"><localTime year="%d" month="%d" dayOfMonth="%d" dayOfWeek="%d" hour="%d" minute="%d" second="%d" /></clockTime>`,
			t.Unix(), d.state.Extras.ClockFormat, d.state.Extras.Brightness, d.state.Extras.ClockUTC,
			t.Year(), int(t.Month())-1, t.Day(), int(t.Weekday()), t.Hour(), t.Minute(), t.Second())
	})

	mux.HandleFunc("POST /addWirelessProfile", d.postWirelessProfile)
	mux.HandleFunc("GET /factoryDefault", d.getFactoryDefault)

	if d.profile.LRStereoCapable {
		get("/getGroup", func() string {
			if d.state.Extras.Group == "" {
				return "<group />"
			}

			return d.state.Extras.Group
		})
		mux.HandleFunc("POST /addGroup", d.postAddGroup)
		mux.HandleFunc("GET /removeGroup", func(w http.ResponseWriter, _ *http.Request) {
			d.mu.Lock()
			d.state.Extras.Group = ""
			d.mu.Unlock()
			writeXML(w, http.StatusOK, "<group />")
		})
	}

	if d.profile.ClockDisplay {
		mux.HandleFunc("POST /clockDisplay", d.postClockDisplay)
		mux.HandleFunc("POST /clockTime", d.postClockTime)
	}
}

func macColons(id string) string {
	var parts []string
	for i := 0; i+2 <= len(id); i += 2 {
		parts = append(parts, id[i:i+2])
	}

	return strings.Join(parts, ":")
}

func (d *Device) hasSource(src string) bool {
	for _, s := range d.profile.Sources {
		if s.Source == src {
			return true
		}
	}

	return false
}

func (d *Device) recentsXML() string {
	var b strings.Builder

	b.WriteString("<recents>")

	now := time.Now().Unix()
	for i, c := range d.state.Extras.Recents {
		fmt.Fprintf(&b, `<recent deviceID="%s" utcTime="%d" id="%d"><contentItem source="%s" type="%s" location="%s" sourceAccount="%s" isPresetable="%t"><itemName>%s</itemName></contentItem></recent>`,
			d.cfg.DeviceID, now-int64(i*60), i, c.Source, esc(c.Type), esc(c.Location), esc(c.SourceAccount), c.IsPresetable, esc(c.ItemName))
	}

	b.WriteString("</recents>")

	return b.String()
}

func (d *Device) netStatsXML() string {
	if d.cfg.Wired {
		return fmt.Sprintf(`<network-data><devices><device deviceID="%s"><interfaces><interface><name>eth0</name><mac-addr>%s</mac-addr><bindings><ipv4address>127.0.0.1</ipv4address></bindings><running>true</running><kind>Wired</kind></interface></interfaces></device></devices></network-data>`,
			d.cfg.DeviceID, d.cfg.DeviceID)
	}

	return fmt.Sprintf(`<network-data><devices><device deviceID="%s"><deviceSerialNumber>FAKE%s</deviceSerialNumber><interfaces><interface><name>eth0</name><mac-addr>%s</mac-addr><bindings><ipv4address>127.0.0.1</ipv4address></bindings><running>true</running><kind>Wireless</kind><ssid>FakeNet</ssid><rssi>Excellent</rssi><frequencyKHz>5180000</frequencyKHz></interface></interfaces></device></devices></network-data>`,
		d.cfg.DeviceID, d.cfg.DeviceID, d.cfg.DeviceID)
}

func (d *Device) getEnterBluetoothPairing(w http.ResponseWriter, _ *http.Request) {
	d.mu.Lock()
	d.state.Extras.BTPairing = true
	d.play(ContentItem{Source: "BLUETOOTH"})
	ev := "<nowPlayingUpdated>" + d.nowPlayingXML() + "</nowPlayingUpdated>"
	d.mu.Unlock()

	d.emit(ev)
	d.okStatus(w, "/enterBluetoothPairing")
}

func (d *Device) getClearBluetoothPaired(w http.ResponseWriter, _ *http.Request) {
	d.mu.Lock()
	d.state.Extras.BTPaired = false
	d.state.Extras.BTClears++
	d.mu.Unlock()

	d.okStatus(w, "/clearBluetoothPaired")
}

// PairPhone simulates a phone pairing while the speaker is in pairing mode.
func (d *Device) PairPhone() {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.state.Extras.BTPaired, d.state.Extras.BTPairing = true, false
}

func (d *Device) postSystemTimeout(w http.ResponseWriter, r *http.Request) {
	var v struct {
		Enabled string `xml:"powersaving_enabled"`
	}
	if err := decode(r, &v); err != nil || (v.Enabled != "true" && v.Enabled != "false") {
		d.badRequest(w)
		return
	}

	d.mu.Lock()
	d.state.Extras.PowerSaving = v.Enabled == "true"
	d.mu.Unlock()

	d.okStatus(w, "/systemtimeout")
}

func (d *Device) postNameSource(w http.ResponseWriter, r *http.Request) {
	var v struct {
		Source   string `xml:"source,attr"`
		ItemName string `xml:"itemName"`
	}
	if err := decode(r, &v); err != nil || strings.TrimSpace(v.ItemName) == "" {
		d.badRequest(w)
		return
	}

	if v.Source != "AUX" {
		d.deviceError(w, http.StatusInternalServerError, 1005, "UNKNOWN_SOURCE_ERROR")
		return
	}

	d.mu.Lock()
	d.state.Extras.AuxLabel = strings.TrimSpace(v.ItemName)
	d.mu.Unlock()

	d.okStatus(w, "/nameSource")
}

func (d *Device) postClockDisplay(w http.ResponseWriter, r *http.Request) {
	var v struct {
		Config struct {
			Enable     *string `xml:"userEnable,attr"`
			Format     string  `xml:"timeFormat,attr"`
			Brightness *int    `xml:"brightnessLevel,attr"`
		} `xml:"clockConfig"`
	}
	if err := decode(r, &v); err != nil {
		d.badRequest(w)
		return
	}

	d.mu.Lock()
	if v.Config.Enable != nil {
		d.state.Extras.ClockOn = *v.Config.Enable == "true"
	}

	if v.Config.Format != "" {
		d.state.Extras.ClockFormat = v.Config.Format
	}

	if v.Config.Brightness != nil {
		d.state.Extras.Brightness = *v.Config.Brightness
	}
	d.mu.Unlock()

	d.okStatus(w, "/clockDisplay")
}

func (d *Device) postClockTime(w http.ResponseWriter, r *http.Request) {
	var v struct {
		UTC int64 `xml:"utcTime,attr"`
	}
	if err := decode(r, &v); err != nil || v.UTC <= 0 {
		d.badRequest(w)
		return
	}

	d.mu.Lock()
	d.state.Extras.ClockUTC = v.UTC
	d.mu.Unlock()

	d.okStatus(w, "/clockTime")
}

func (d *Device) postWirelessProfile(w http.ResponseWriter, r *http.Request) {
	var v struct {
		Profile struct {
			SSID     string `xml:"ssid,attr"`
			Password string `xml:"password,attr"`
			Security string `xml:"securityType,attr"`
		} `xml:"profile"`
	}
	if err := decode(r, &v); err != nil || v.Profile.SSID == "" {
		d.badRequest(w)
		return
	}

	d.mu.Lock()
	d.state.Extras.WiFiProfiles = append(d.state.Extras.WiFiProfiles, v.Profile.SSID)
	d.mu.Unlock()

	d.okStatus(w, "/addWirelessProfile")
}

func (d *Device) getFactoryDefault(w http.ResponseWriter, _ *http.Request) {
	d.mu.Lock()
	d.state.Presets = [6]*Preset{}
	d.state.Name = "Bose SoundTouch"
	d.state.Extras.FactoryResets++
	d.mu.Unlock()

	d.okStatus(w, "/factoryDefault")
}

func (d *Device) postAddGroup(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<16))
	if err != nil || !strings.Contains(string(raw), "<roles>") {
		d.badRequest(w)
		return
	}

	body := strings.Replace(string(raw), "<group>", `<group id="1">`, 1)
	body = strings.Replace(body, "</group>", "<status>GROUP_OK</status></group>", 1)

	d.mu.Lock()
	d.state.Extras.Group = body
	d.mu.Unlock()

	writeXML(w, http.StatusOK, body)
}
