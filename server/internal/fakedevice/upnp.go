package fakedevice

import (
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// upnpHandler implements a minimal MediaRenderer: a device description and
// the AVTransport actions SetAVTransportURI, Play, Pause and Stop.
func (d *Device) upnpHandler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /XD/BO5EBO5E-F00D-F00D-FEED-"+d.cfg.DeviceID+".xml", d.upnpDescription)
	mux.HandleFunc("GET /description.xml", d.upnpDescription)
	mux.HandleFunc("POST /AVTransport/Control", d.avTransportControl)

	return mux
}

func (d *Device) upnpDescription(w http.ResponseWriter, _ *http.Request) {
	d.mu.Lock()
	name := d.state.Name
	d.mu.Unlock()

	w.Header().Set("Content-Type", "text/xml")
	_, _ = fmt.Fprintf(w, `<?xml version="1.0"?>
<root xmlns="urn:schemas-upnp-org:device-1-0"><specVersion><major>1</major><minor>0</minor></specVersion>
<device><deviceType>urn:schemas-upnp-org:device:MediaRenderer:1</deviceType><friendlyName>%s</friendlyName>
<manufacturer>Bose Corporation</manufacturer><modelName>%s</modelName><serialNumber>%s</serialNumber>
<UDN>uuid:BO5EBO5E-F00D-F00D-FEED-%s</UDN>
<serviceList><service><serviceType>urn:schemas-upnp-org:service:AVTransport:1</serviceType><serviceId>urn:upnp-org:serviceId:AVTransport</serviceId>
<controlURL>/AVTransport/Control</controlURL><eventSubURL>/AVTransport/Event</eventSubURL><SCPDURL>/AVTransport/scpd.xml</SCPDURL></service></serviceList>
</device></root>`, esc(name), esc(d.profile.TypeName), d.cfg.DeviceID, d.cfg.DeviceID)
}

func (d *Device) avTransportControl(w http.ResponseWriter, r *http.Request) {
	action := strings.Trim(r.Header.Get("SOAPAction"), `"`)
	if i := strings.LastIndex(action, "#"); i >= 0 {
		action = action[i+1:]
	}

	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))

	switch action {
	case "SetAVTransportURI":
		var env struct {
			URI  string `xml:"Body>SetAVTransportURI>CurrentURI"`
			Meta string `xml:"Body>SetAVTransportURI>CurrentURIMetaData"`
		}
		if err := xml.Unmarshal(body, &env); err != nil || env.URI == "" {
			soapFault(w, 402, "Invalid Args")
			return
		}

		var didl struct {
			Title string `xml:"item>title"`
		}
		_ = xml.Unmarshal([]byte(env.Meta), &didl)

		d.mu.Lock()
		d.state.AVTransport = env.URI
		d.state.AVTitle = didl.Title
		d.mu.Unlock()
	case "Play":
		d.mu.Lock()
		if d.state.AVTransport == "" {
			d.mu.Unlock()
			soapFault(w, 701, "Transition not available")

			return
		}

		name := d.state.AVTitle
		if name == "" {
			name = d.state.AVTransport
		}

		d.play(ContentItem{Source: "UPNP", SourceAccount: "UPnPUserName", Location: d.state.AVTransport, ItemName: name})
		d.state.UPnPPlays = append(d.state.UPnPPlays, d.state.AVTransport)
		ev := "<nowPlayingUpdated>" + d.nowPlayingXML() + "</nowPlayingUpdated>"
		d.mu.Unlock()
		d.emit(ev)
	case "Pause":
		d.mu.Lock()
		d.state.PlayStatus = "PAUSE_STATE"
		d.mu.Unlock()
	case "Stop":
		d.mu.Lock()
		d.state.PlayStatus = "STOP_STATE"
		d.mu.Unlock()
	default:
		soapFault(w, 401, "Invalid Action")
		return
	}

	w.Header().Set("Content-Type", `text/xml; charset="utf-8"`)
	_, _ = fmt.Fprintf(w, `<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/">`+
		`<s:Body><u:%sResponse xmlns:u="urn:schemas-upnp-org:service:AVTransport:1"/></s:Body></s:Envelope>`, action)
}

func soapFault(w http.ResponseWriter, code int, desc string) {
	w.Header().Set("Content-Type", `text/xml; charset="utf-8"`)
	w.WriteHeader(http.StatusInternalServerError)
	_, _ = fmt.Fprintf(w, `<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><s:Fault>`+
		`<faultcode>s:Client</faultcode><faultstring>UPnPError</faultstring><detail><UPnPError xmlns="urn:schemas-upnp-org:control-1-0">`+
		`<errorCode>%d</errorCode><errorDescription>%s</errorDescription></UPnPError></detail></s:Fault></s:Body></s:Envelope>`, code, desc)
}

// FinishTrack simulates the end of the track the UPnP renderer plays.
func (d *Device) FinishTrack() {
	d.mu.Lock()
	d.state.PlayStatus = "STOP_STATE"
	ev := "<nowPlayingUpdated>" + d.nowPlayingXML() + "</nowPlayingUpdated>"
	d.mu.Unlock()
	d.emit(ev)
}
