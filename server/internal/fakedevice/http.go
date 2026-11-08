package fakedevice

import (
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const xmlHeader = `<?xml version="1.0" encoding="UTF-8" ?>`

func esc(s string) string {
	var b strings.Builder

	_ = xml.EscapeText(&b, []byte(s))

	return b.String()
}

func writeXML(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "text/xml; charset=UTF-8")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, xmlHeader+body)
}

// notFound mirrors the HTML page the RomPager server on real devices returns.
func notFound(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html")
	w.WriteHeader(http.StatusNotFound)
	_, _ = fmt.Fprintf(w, "<html>\n<head>\n<title>Object Not Found</title>\n</head>\n<body>\n<h1>Object Not Found</h1>\n"+
		"The requested URL '%s' was not found on the RomPager Advanced server.<p>\n\n</body>\n</html>\n", esc(r.URL.Path))
}

func (d *Device) deviceError(w http.ResponseWriter, status, code int, name string) {
	writeXML(w, status, fmt.Sprintf(`<errors deviceID="%s"><error value="%d" name="%s" severity="Unknown">%d</error></errors>`,
		d.cfg.DeviceID, code, name, code))
}

func (d *Device) okStatus(w http.ResponseWriter, path string) {
	writeXML(w, http.StatusOK, "<status>"+path+"</status>")
}

func (d *Device) httpHandler() http.Handler {
	mux := http.NewServeMux()

	get := func(path string, fn func() string) {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, _ *http.Request) {
			d.mu.Lock()
			body := fn()
			d.mu.Unlock()
			writeXML(w, http.StatusOK, body)
		})
	}

	get("/info", d.infoXML)
	get("/now_playing", d.nowPlayingXML)
	get("/sources", d.sourcesXML)
	get("/presets", d.presetsXML)
	get("/volume", d.volumeXML)
	get("/bass", d.bassXML)
	get("/bassCapabilities", d.bassCapsXML)
	get("/capabilities", d.capabilitiesXML)
	get("/getZone", d.zoneXML)
	get("/name", func() string { return "<name>" + esc(d.state.Name) + "</name>" })
	get("/networkInfo", d.networkInfoXML)
	d.registerExtras(mux, get)

	if d.profile.ProductDSP {
		get("/audiodspcontrols", d.dspXML)
		get("/audioproducttonecontrols", d.toneXML)
		get("/audioproductlevelcontrols", d.levelXML)
		mux.HandleFunc("POST /audiodspcontrols", d.postDSP)
	}

	if d.profile.ProductHDMI {
		get("/productcechdmicontrol", func() string {
			return fmt.Sprintf(`<productcechdmicontrol cecmode="%s" />`, d.state.DSP.CECMode)
		})
		get("/producthdmiassignmentcontrols", func() string {
			return fmt.Sprintf(`<producthdmiassignmentcontrols hdmiinputselection_01="%s" />`, d.state.DSP.HDMIAssignment)
		})
		mux.HandleFunc("POST /productcechdmicontrol", d.postCEC)
		mux.HandleFunc("POST /producthdmiassignmentcontrols", d.postHDMI)
		mux.HandleFunc("POST /audioproducttonecontrols", d.postTone)
		mux.HandleFunc("POST /audioproductlevelcontrols", d.postLevels)
	}

	if d.profile.SpeakerTTS {
		mux.HandleFunc("POST /speaker", d.postSpeaker)
	}

	mux.HandleFunc("POST /setMargeAccount", d.postSetMargeAccount)
	mux.HandleFunc("POST /key", d.postKey)
	mux.HandleFunc("POST /volume", d.postVolume)
	mux.HandleFunc("POST /bass", d.postBass)
	mux.HandleFunc("POST /select", d.postSelect)
	mux.HandleFunc("POST /name", d.postName)
	mux.HandleFunc("POST /storePreset", d.postStorePreset)
	mux.HandleFunc("POST /removePreset", d.postRemovePreset)
	mux.HandleFunc("POST /setZone", d.postSetZone)
	mux.HandleFunc("POST /addZoneSlave", d.postAddZoneSlave)
	mux.HandleFunc("POST /removeZoneSlave", d.postRemoveZoneSlave)
	mux.HandleFunc("/", notFound)

	return mux
}

// --- XML renderers (caller holds d.mu) ---

func (d *Device) infoXML() string {
	s := &d.state
	account := ""

	if s.AccountUUID != "" {
		account = "<margeAccountUUID>" + esc(s.AccountUUID) + "</margeAccountUUID>"
	}

	return fmt.Sprintf(`<info deviceID="%[1]s"><name>%[2]s</name><type>%[3]s</type>%[4]s`+
		`<components><component><componentCategory>SCM</componentCategory><softwareVersion>%[5]s</softwareVersion><serialNumber>FAKE%[1]s</serialNumber></component>`+
		`<component><componentCategory>PackagedProduct</componentCategory><serialNumber>FAKEPP%[1]s</serialNumber></component></components>`+
		`<margeURL>%[6]s</margeURL><networkInfo type="SCM"><macAddress>%[1]s</macAddress><ipAddress>%[7]s</ipAddress></networkInfo>`+
		`<moduleType>%[8]s</moduleType><variant>%[9]s</variant><variantMode>normal</variantMode><countryCode>DE</countryCode><regionCode>DE</regionCode></info>`,
		d.cfg.DeviceID, esc(s.Name), esc(d.profile.TypeName), account, esc(d.profile.Firmware),
		esc(s.Runtime.Marge), esc(d.cfg.IP), d.profile.ModuleType, d.profile.Variant)
}

func contentItemXML(c ContentItem) string {
	var b strings.Builder

	fmt.Fprintf(&b, `<ContentItem source="%s"`, esc(c.Source))

	if c.Type != "" {
		fmt.Fprintf(&b, ` type="%s"`, esc(c.Type))
	}

	if c.Location != "" {
		fmt.Fprintf(&b, ` location="%s"`, esc(c.Location))
	}

	if c.SourceAccount != "" || c.Source == "LOCAL_INTERNET_RADIO" {
		fmt.Fprintf(&b, ` sourceAccount="%s"`, esc(c.SourceAccount))
	}

	fmt.Fprintf(&b, ` isPresetable="%t"`, c.IsPresetable)

	if c.ItemName == "" && c.ContainerArt == "" {
		b.WriteString(" />")
		return b.String()
	}

	b.WriteString(">")

	if c.ItemName != "" {
		b.WriteString("<itemName>" + esc(c.ItemName) + "</itemName>")
	}

	if c.ContainerArt != "" {
		b.WriteString("<containerArt>" + esc(c.ContainerArt) + "</containerArt>")
	}

	b.WriteString("</ContentItem>")

	return b.String()
}

func (d *Device) nowPlayingXML() string {
	s := &d.state
	if s.Standby {
		return fmt.Sprintf(`<nowPlaying deviceID="%s" source="STANDBY"><ContentItem source="STANDBY" isPresetable="false" /></nowPlaying>`, d.cfg.DeviceID)
	}

	c := s.Playing

	var extra string

	switch c.Source {
	case "LOCAL_INTERNET_RADIO", "TUNEIN":
		extra = fmt.Sprintf(`<track>%s</track><artist></artist><album></album><stationName>%s</stationName>`+
			`<art artImageStatus="SHOW_DEFAULT_IMAGE" /><playStatus>%s</playStatus><streamType>RADIO_STREAMING</streamType>`,
			esc(c.ItemName), esc(c.ItemName), s.PlayStatus)
	case "PRODUCT":
		extra = "<playStatus>PLAY_STATE</playStatus>"
	default:
		extra = "<playStatus>" + s.PlayStatus + "</playStatus>"
	}

	acct := ""
	if c.SourceAccount != "" {
		acct = fmt.Sprintf(` sourceAccount="%s"`, esc(c.SourceAccount))
	}

	return fmt.Sprintf(`<nowPlaying deviceID="%s" source="%s"%s>%s%s</nowPlaying>`,
		d.cfg.DeviceID, esc(c.Source), acct, contentItemXML(c), extra)
}

func (d *Device) sourcesXML() string {
	var b strings.Builder

	fmt.Fprintf(&b, `<sources deviceID="%s">`, d.cfg.DeviceID)

	for _, s := range d.profile.Sources {
		switch s.Source {
		case "AUX":
			s.Label = d.state.Extras.AuxLabel
		case "BLUETOOTH":
			if d.state.Extras.BTPaired {
				s.Status = "READY"
			}
		}

		fmt.Fprintf(&b, `<sourceItem source="%s"`, s.Source)

		if s.SourceAccount != "" {
			fmt.Fprintf(&b, ` sourceAccount="%s"`, esc(s.SourceAccount))
		}

		fmt.Fprintf(&b, ` status="%s" isLocal="%t" multiroomallowed="%t"`, s.Status, s.IsLocal, s.Multiroom)

		if s.Label == "" {
			b.WriteString(" />")
		} else {
			b.WriteString(">" + esc(s.Label) + "</sourceItem>")
		}
	}

	b.WriteString("</sources>")

	return b.String()
}

func (d *Device) presetsXML() string {
	var b strings.Builder

	b.WriteString("<presets>")

	for _, p := range d.state.Presets {
		if p == nil {
			continue
		}

		fmt.Fprintf(&b, `<preset id="%d" createdOn="%d" updatedOn="%d">%s</preset>`, p.ID, p.Created, p.Updated, contentItemXML(p.Content))
	}

	b.WriteString("</presets>")

	return b.String()
}

func (d *Device) volumeXML() string {
	return fmt.Sprintf(`<volume deviceID="%s"><targetvolume>%d</targetvolume><actualvolume>%d</actualvolume><muteenabled>%t</muteenabled></volume>`,
		d.cfg.DeviceID, d.state.Volume, d.state.Volume, d.state.Muted)
}

func (d *Device) bassXML() string {
	return fmt.Sprintf(`<bass deviceID="%s"><targetbass>%d</targetbass><actualbass>%d</actualbass></bass>`, d.cfg.DeviceID, d.state.Bass, d.state.Bass)
}

func (d *Device) bassCapsXML() string {
	c := d.profile.Bass

	return fmt.Sprintf(`<bassCapabilities deviceID="%s"><bassAvailable>%t</bassAvailable><bassMin>%d</bassMin><bassMax>%d</bassMax><bassDefault>%d</bassDefault></bassCapabilities>`,
		d.cfg.DeviceID, c.Available, c.Min, c.Max, c.Default)
}

func (d *Device) capabilitiesXML() string {
	var caps strings.Builder

	caps.WriteString(`<capability name="systemtimeout" url="/systemtimeout" info="" />`)

	if d.profile.ProductDSP {
		caps.WriteString(`<capability name="audiodspcontrols" url="/audiodspcontrols" info="" />`)
		caps.WriteString(`<capability name="audioproducttonecontrols" url="/audioproducttonecontrols" info="" />`)
		caps.WriteString(`<capability name="audioproductlevelcontrols" url="/audioproductlevelcontrols" info="" />`)
	}

	if d.profile.ProductHDMI {
		caps.WriteString(`<capability name="productcechdmicontrol" url="/productcechdmicontrol" info="" />`)
		caps.WriteString(`<capability name="producthdmiassignmentcontrols" url="/producthdmiassignmentcontrols" info="" />`)
	}

	return fmt.Sprintf(`<capabilities deviceID="%s"><networkConfig><dualMode>true</dualMode><wsapiproxy>true</wsapiproxy></networkConfig>`+
		`<dspCapabilities><dspMonoStereo available="%t" /></dspCapabilities><lightswitch>false</lightswitch><clockDisplay>%t</clockDisplay>%s`+
		`<lrStereoCapable>%t</lrStereoCapable><bcoresetCapable>false</bcoresetCapable><disablePowerSaving>true</disablePowerSaving></capabilities>`,
		d.cfg.DeviceID, d.profile.LRStereoCapable, d.profile.ClockDisplay, caps.String(), d.profile.LRStereoCapable)
}

func (d *Device) zoneXML() string {
	z := d.state.Zone
	if z == nil {
		return "<zone />"
	}

	var b strings.Builder

	fmt.Fprintf(&b, `<zone master="%s" senderIPAddress="%s">`, z.Master, esc(z.SenderIP))

	for _, m := range z.Members {
		fmt.Fprintf(&b, `<member ipaddress="%s">%s</member>`, esc(m.IP), esc(m.DeviceID))
	}

	b.WriteString("</zone>")

	return b.String()
}

func (d *Device) networkInfoXML() string {
	return fmt.Sprintf(`<networkInfo wifiProfileCount="1"><interfaces>`+
		`<interface type="WIFI_INTERFACE" name="wlan0" macAddress="%s" ipAddress="%s" ssid="FakeNet" frequencyKHz="2412000" state="NETWORK_WIFI_CONNECTED" signal="EXCELLENT_SIGNAL" mode="STATION" />`+
		`</interfaces></networkInfo>`, d.cfg.DeviceID, esc(d.cfg.IP))
}

func (d *Device) dspXML() string {
	// The real ST300 reports AUDIO_MODE_DIRECT as current mode although it is
	// not in the supported list (testdata/st300-real/audiodspcontrols.xml).
	return fmt.Sprintf(`<audiodspcontrols audiomode="%s" videosyncaudiodelay="%d" supportedaudiomodes="AUDIO_MODE_NORMAL|AUDIO_MODE_DIALOG" />`,
		d.state.DSP.AudioMode, d.state.DSP.VideoSyncDelay)
}

func (d *Device) toneXML() string {
	return fmt.Sprintf(`<audioproducttonecontrols><bass value="%d" minValue="-100" maxValue="100" step="25" /><treble value="%d" minValue="-100" maxValue="100" step="25" /></audioproducttonecontrols>`,
		d.state.DSP.Bass, d.state.DSP.Treble)
}

func (d *Device) levelXML() string {
	return fmt.Sprintf(`<audioproductlevelcontrols><frontCenterSpeakerLevel value="%d" minValue="-100" maxValue="100" step="10" /><rearSurroundSpeakersLevel value="%d" minValue="-100" maxValue="100" step="10" /></audioproductlevelcontrols>`,
		d.state.DSP.CenterLevel, d.state.DSP.RearLevel)
}

// --- request payloads ---

type xmlContentItem struct {
	Source        string `xml:"source,attr"`
	Type          string `xml:"type,attr"`
	Location      string `xml:"location,attr"`
	SourceAccount string `xml:"sourceAccount,attr"`
	IsPresetable  string `xml:"isPresetable,attr"`
	ItemName      string `xml:"itemName"`
	ContainerArt  string `xml:"containerArt"`
}

func (x xmlContentItem) toContent() ContentItem {
	return ContentItem{
		Source: x.Source, Type: x.Type, Location: x.Location, SourceAccount: x.SourceAccount,
		ItemName: x.ItemName, ContainerArt: x.ContainerArt, IsPresetable: x.IsPresetable != "false",
	}
}

func decode(r *http.Request, v any) error {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return err
	}

	return xml.Unmarshal(body, v)
}

func (d *Device) badRequest(w http.ResponseWriter) {
	d.deviceError(w, http.StatusBadRequest, 1019, "CLIENT_XML_ERROR")
}

// --- POST handlers ---

func (d *Device) postKey(w http.ResponseWriter, r *http.Request) {
	var k struct {
		State string `xml:"state,attr"`
		Value string `xml:",chardata"`
	}
	if err := decode(r, &k); err != nil || k.Value == "" {
		d.badRequest(w)
		return
	}

	key := strings.TrimSpace(k.Value)

	d.mu.Lock()

	var events []string

	switch {
	case k.State == "press" && key == "POWER":
		d.state.Standby = !d.state.Standby
		if !d.state.Standby && d.state.Playing.Source == "STANDBY" {
			d.state.Playing = ContentItem{Source: "AUX", SourceAccount: "AUX", ItemName: "AUX IN"}
			d.state.PlayStatus = "PLAY_STATE"
		}

		events = append(events, "<nowPlayingUpdated>"+d.nowPlayingXML()+"</nowPlayingUpdated>")
	case k.State == "release" && strings.HasPrefix(key, "PRESET_"):
		n, _ := strconv.Atoi(strings.TrimPrefix(key, "PRESET_"))
		if n >= 1 && n <= 6 && d.state.Presets[n-1] != nil {
			d.play(d.state.Presets[n-1].Content)
			events = append(events, "<nowPlayingUpdated>"+d.nowPlayingXML()+"</nowPlayingUpdated>")
		}
	case k.State == "press":
		switch key {
		case "PLAY":
			d.state.PlayStatus = "PLAY_STATE"
		case "PAUSE":
			d.state.PlayStatus = "PAUSE_STATE"
		case "PLAY_PAUSE":
			if d.state.PlayStatus == "PLAY_STATE" {
				d.state.PlayStatus = "PAUSE_STATE"
			} else {
				d.state.PlayStatus = "PLAY_STATE"
			}
		case "STOP":
			d.state.PlayStatus = "STOP_STATE"
		case "MUTE":
			d.state.Muted = !d.state.Muted
			events = append(events, "<volumeUpdated>"+d.volumeXML()+"</volumeUpdated>")
		case "VOLUME_UP":
			d.state.Volume = min(100, d.state.Volume+2)
			events = append(events, "<volumeUpdated>"+d.volumeXML()+"</volumeUpdated>")
		case "VOLUME_DOWN":
			d.state.Volume = max(0, d.state.Volume-2)
			events = append(events, "<volumeUpdated>"+d.volumeXML()+"</volumeUpdated>")
		}

		if strings.HasPrefix(key, "PLAY") || key == "PAUSE" || key == "STOP" {
			events = append(events, "<nowPlayingUpdated>"+d.nowPlayingXML()+"</nowPlayingUpdated>")
		}
	}
	d.mu.Unlock()

	d.emit(events...)
	d.okStatus(w, "/key")
}

// play switches to content (caller holds d.mu).
func (d *Device) play(c ContentItem) {
	if c.Source != "STANDBY" {
		d.state.Extras.Recents = append([]ContentItem{c}, d.state.Extras.Recents...)
		if len(d.state.Extras.Recents) > 20 {
			d.state.Extras.Recents = d.state.Extras.Recents[:20]
		}
	}

	d.state.Standby = false
	d.state.Playing = c
	d.state.PlayStatus = "PLAY_STATE"
}

func (d *Device) postVolume(w http.ResponseWriter, r *http.Request) {
	var v struct {
		Value string `xml:",chardata"`
	}

	n, err := 0, decode(r, &v)
	if err == nil {
		n, err = strconv.Atoi(strings.TrimSpace(v.Value))
	}

	if err != nil || n < 0 || n > 100 {
		d.badRequest(w)
		return
	}

	d.mu.Lock()
	d.state.Volume = n
	ev := "<volumeUpdated>" + d.volumeXML() + "</volumeUpdated>"
	d.mu.Unlock()

	d.emit(ev)
	d.okStatus(w, "/volume")
}

func (d *Device) postBass(w http.ResponseWriter, r *http.Request) {
	var v struct {
		Value string `xml:",chardata"`
	}

	n, err := 0, decode(r, &v)
	if err == nil {
		n, err = strconv.Atoi(strings.TrimSpace(v.Value))
	}

	caps := d.profile.Bass
	if err != nil || !caps.Available || n < caps.Min || n > caps.Max {
		d.badRequest(w)
		return
	}

	d.mu.Lock()
	d.state.Bass = n
	ev := "<bassUpdated />"
	d.mu.Unlock()

	d.emit(ev)
	d.okStatus(w, "/bass")
}

func (d *Device) sourceReady(source, account string) bool {
	for _, s := range d.profile.Sources {
		if s.Source != source {
			continue
		}

		if source == "PRODUCT" && s.SourceAccount != account {
			continue
		}

		return true
	}

	return false
}

func (d *Device) postSelect(w http.ResponseWriter, r *http.Request) {
	var c xmlContentItem
	if err := decode(r, &c); err != nil || c.Source == "" {
		d.badRequest(w)
		return
	}

	if !d.sourceReady(c.Source, c.SourceAccount) {
		d.deviceError(w, http.StatusInternalServerError, 1005, "UNKNOWN_SOURCE_ERROR")
		return
	}

	d.mu.Lock()
	d.play(c.toContent())
	ev := "<nowPlayingUpdated>" + d.nowPlayingXML() + "</nowPlayingUpdated>"
	d.mu.Unlock()

	d.emit(ev)
	d.okStatus(w, "/select")
}

func (d *Device) postName(w http.ResponseWriter, r *http.Request) {
	var n struct {
		Value string `xml:",chardata"`
	}
	if err := decode(r, &n); err != nil || strings.TrimSpace(n.Value) == "" {
		d.badRequest(w)
		return
	}

	d.mu.Lock()
	d.state.Name = strings.TrimSpace(n.Value)
	body := d.infoXML()
	d.mu.Unlock()

	d.emit("<nameUpdated />")
	writeXML(w, http.StatusOK, body)
}

func (d *Device) postStorePreset(w http.ResponseWriter, r *http.Request) {
	var p struct {
		ID      int            `xml:"id,attr"`
		Content xmlContentItem `xml:"ContentItem"`
	}
	if err := decode(r, &p); err != nil || p.ID < 1 || p.ID > 6 || p.Content.Source == "" {
		d.badRequest(w)
		return
	}

	now := time.Now().Unix()

	d.mu.Lock()

	created := now
	if old := d.state.Presets[p.ID-1]; old != nil {
		created = old.Created
	}

	d.state.Presets[p.ID-1] = &Preset{ID: p.ID, Content: p.Content.toContent(), Created: created, Updated: now}
	body := d.presetsXML()
	d.mu.Unlock()

	d.emit("<presetsUpdated>" + body + "</presetsUpdated>")
	writeXML(w, http.StatusOK, body)
}

func (d *Device) postRemovePreset(w http.ResponseWriter, r *http.Request) {
	var p struct {
		ID int `xml:"id,attr"`
	}
	if err := decode(r, &p); err != nil || p.ID < 1 || p.ID > 6 {
		d.badRequest(w)
		return
	}

	d.mu.Lock()
	d.state.Presets[p.ID-1] = nil
	body := d.presetsXML()
	d.mu.Unlock()

	d.emit("<presetsUpdated>" + body + "</presetsUpdated>")
	writeXML(w, http.StatusOK, body)
}

type xmlZone struct {
	Master   string `xml:"master,attr"`
	SenderIP string `xml:"senderIPAddress,attr"`
	Members  []struct {
		IP string `xml:"ipaddress,attr"`
		ID string `xml:",chardata"`
	} `xml:"member"`
}

func (z xmlZone) members() []ZoneMember {
	out := make([]ZoneMember, 0, len(z.Members))
	for _, m := range z.Members {
		out = append(out, ZoneMember{DeviceID: strings.TrimSpace(m.ID), IP: m.IP})
	}

	return out
}

func (d *Device) zoneEvent() string {
	return "<zoneUpdated>" + d.zoneXML() + "</zoneUpdated>"
}

func (d *Device) postSetZone(w http.ResponseWriter, r *http.Request) {
	var z xmlZone
	if err := decode(r, &z); err != nil || z.Master == "" {
		d.badRequest(w)
		return
	}

	d.mu.Lock()
	if len(z.Members) == 0 {
		d.state.Zone = nil
	} else {
		d.state.Zone = &Zone{Master: z.Master, SenderIP: z.SenderIP, Members: z.members()}
	}
	ev := d.zoneEvent()
	d.mu.Unlock()

	d.emit(ev)
	d.okStatus(w, "/setZone")
}

func (d *Device) postAddZoneSlave(w http.ResponseWriter, r *http.Request) {
	var z xmlZone
	if err := decode(r, &z); err != nil || z.Master == "" || len(z.Members) == 0 {
		d.badRequest(w)
		return
	}

	d.mu.Lock()
	if d.state.Zone == nil {
		d.state.Zone = &Zone{Master: z.Master, SenderIP: d.cfg.IP}
	}

	for _, m := range z.members() {
		found := false

		for _, existing := range d.state.Zone.Members {
			if existing.DeviceID == m.DeviceID {
				found = true
			}
		}

		if !found {
			d.state.Zone.Members = append(d.state.Zone.Members, m)
		}
	}
	ev := d.zoneEvent()
	d.mu.Unlock()

	d.emit(ev)
	d.okStatus(w, "/addZoneSlave")
}

func (d *Device) postRemoveZoneSlave(w http.ResponseWriter, r *http.Request) {
	var z xmlZone
	if err := decode(r, &z); err != nil || z.Master == "" {
		d.badRequest(w)
		return
	}

	d.mu.Lock()
	if d.state.Zone != nil {
		remove := map[string]bool{}
		for _, m := range z.members() {
			remove[m.DeviceID] = true
		}

		kept := d.state.Zone.Members[:0]

		for _, m := range d.state.Zone.Members {
			if !remove[m.DeviceID] {
				kept = append(kept, m)
			}
		}

		d.state.Zone.Members = kept
		if len(kept) == 0 {
			d.state.Zone = nil
		}
	}
	ev := d.zoneEvent()
	d.mu.Unlock()

	d.emit(ev)
	d.okStatus(w, "/removeZoneSlave")
}

func (d *Device) postDSP(w http.ResponseWriter, r *http.Request) {
	var v struct {
		AudioMode string `xml:"audiomode,attr"`
		Delay     string `xml:"videosyncaudiodelay,attr"`
	}
	if err := decode(r, &v); err != nil {
		d.badRequest(w)
		return
	}

	d.mu.Lock()
	if v.AudioMode != "" {
		d.state.DSP.AudioMode = v.AudioMode
	}

	if v.Delay != "" {
		if n, err := strconv.Atoi(v.Delay); err == nil {
			d.state.DSP.VideoSyncDelay = n
		}
	}
	d.mu.Unlock()

	d.emit("<audiodspcontrols />")
	d.okStatus(w, "/audiodspcontrols")
}

func (d *Device) postCEC(w http.ResponseWriter, r *http.Request) {
	var v struct {
		Mode string `xml:"cecmode,attr"`
	}
	if err := decode(r, &v); err != nil || !strings.HasPrefix(v.Mode, "CEC_MODE_") {
		d.badRequest(w)
		return
	}

	d.mu.Lock()
	d.state.DSP.CECMode = v.Mode
	d.mu.Unlock()

	d.okStatus(w, "/productcechdmicontrol")
}

func (d *Device) postSpeaker(w http.ResponseWriter, r *http.Request) {
	var v struct {
		URL string `xml:"url"`
	}
	if err := decode(r, &v); err != nil || v.URL == "" {
		d.badRequest(w)
		return
	}

	d.mu.Lock()
	d.state.SpeakerPlay = append(d.state.SpeakerPlay, v.URL)
	d.mu.Unlock()

	d.okStatus(w, "/speaker")
}

func (d *Device) postSetMargeAccount(w http.ResponseWriter, r *http.Request) {
	var v struct {
		AccountID string `xml:"accountId"`
	}
	if err := decode(r, &v); err != nil || strings.TrimSpace(v.AccountID) == "" {
		d.badRequest(w)
		return
	}

	d.mu.Lock()
	d.state.AccountUUID = strings.TrimSpace(v.AccountID)
	d.mu.Unlock()

	d.okStatus(w, "/setMargeAccount")
}

func (d *Device) postHDMI(w http.ResponseWriter, r *http.Request) {
	var v struct {
		Sel string `xml:"hdmiinputselection_01,attr"`
	}
	if err := decode(r, &v); err != nil || !strings.HasPrefix(v.Sel, "HDMI_IN_BUTTON_") {
		d.badRequest(w)
		return
	}

	d.mu.Lock()
	d.state.DSP.HDMIAssignment = v.Sel
	d.mu.Unlock()

	d.okStatus(w, "/producthdmiassignmentcontrols")
}

type xmlValue struct {
	Value *int `xml:"value,attr"`
}

func (d *Device) postTone(w http.ResponseWriter, r *http.Request) {
	var v struct {
		Bass   *xmlValue `xml:"bass"`
		Treble *xmlValue `xml:"treble"`
	}
	if err := decode(r, &v); err != nil {
		d.badRequest(w)
		return
	}

	d.mu.Lock()
	if v.Bass != nil && v.Bass.Value != nil {
		d.state.DSP.Bass = *v.Bass.Value
	}

	if v.Treble != nil && v.Treble.Value != nil {
		d.state.DSP.Treble = *v.Treble.Value
	}
	d.mu.Unlock()

	d.okStatus(w, "/audioproducttonecontrols")
}

func (d *Device) postLevels(w http.ResponseWriter, r *http.Request) {
	var v struct {
		Center *xmlValue `xml:"frontCenterSpeakerLevel"`
		Rear   *xmlValue `xml:"rearSurroundSpeakersLevel"`
	}
	if err := decode(r, &v); err != nil {
		d.badRequest(w)
		return
	}

	d.mu.Lock()
	if v.Center != nil && v.Center.Value != nil {
		d.state.DSP.CenterLevel = *v.Center.Value
	}

	if v.Rear != nil && v.Rear.Value != nil {
		d.state.DSP.RearLevel = *v.Rear.Value
	}
	d.mu.Unlock()

	d.okStatus(w, "/audioproductlevelcontrols")
}
