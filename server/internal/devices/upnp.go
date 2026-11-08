package devices

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// TrackMeta describes a track handed to a speaker over UPnP. The speaker
// shows title and artist in its now playing.
type TrackMeta struct {
	Title  string
	Artist string
	Album  string
	Mime   string // e.g. audio/mpeg; empty lets the speaker guess
}

// PlayUPnP makes the speaker play url through its UPnP renderer (AVTransport
// on port 8091). This needs no cloud and works on every SoundTouch speaker;
// the URL must be plain http.
func PlayUPnP(ctx context.Context, ep Endpoint, url string, meta TrackMeta, timeout time.Duration) error {
	if !strings.HasPrefix(url, "http://") {
		return fmt.Errorf("speakers only play plain http:// URLs over UPnP")
	}

	if err := avTransport(ctx, ep, "SetAVTransportURI",
		"<CurrentURI>"+xmlText(url)+"</CurrentURI><CurrentURIMetaData>"+xmlText(didl(url, meta))+"</CurrentURIMetaData>", timeout); err != nil {
		return err
	}

	return avTransport(ctx, ep, "Play", "<Speed>1</Speed>", timeout)
}

// StopUPnP stops the UPnP renderer.
func StopUPnP(ctx context.Context, ep Endpoint, timeout time.Duration) error {
	return avTransport(ctx, ep, "Stop", "", timeout)
}

func didl(url string, m TrackMeta) string {
	mime := m.Mime
	if mime == "" {
		mime = "*"
	}

	var b strings.Builder

	b.WriteString(`<DIDL-Lite xmlns="urn:schemas-upnp-org:metadata-1-0/DIDL-Lite/" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:upnp="urn:schemas-upnp-org:metadata-1-0/upnp/">`)
	b.WriteString(`<item id="touchhub" parentID="0" restricted="1">`)
	b.WriteString("<dc:title>" + xmlText(firstNonEmptyStr(m.Title, "TouchHub")) + "</dc:title>")

	if m.Artist != "" {
		b.WriteString("<upnp:artist>" + xmlText(m.Artist) + "</upnp:artist>")
	}

	if m.Album != "" {
		b.WriteString("<upnp:album>" + xmlText(m.Album) + "</upnp:album>")
	}

	b.WriteString("<upnp:class>object.item.audioItem.musicTrack</upnp:class>")
	b.WriteString(`<res protocolInfo="http-get:*:` + xmlText(mime) + `:*">` + xmlText(url) + "</res>")
	b.WriteString("</item></DIDL-Lite>")

	return b.String()
}

func firstNonEmptyStr(v ...string) string {
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}

	return ""
}

func xmlText(s string) string {
	var b strings.Builder

	_ = xml.EscapeText(&b, []byte(s))

	return b.String()
}

func avTransport(ctx context.Context, ep Endpoint, action, inner string, timeout time.Duration) error {
	port := ep.UPnPPort
	if port == 0 {
		port = PortUPnP
	}

	body := `<?xml version="1.0" encoding="utf-8"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body>` +
		`<u:` + action + ` xmlns:u="urn:schemas-upnp-org:service:AVTransport:1"><InstanceID>0</InstanceID>` + inner + `</u:` + action + `></s:Body></s:Envelope>`

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+ep.Host+":"+strconv.Itoa(port)+"/AVTransport/Control", strings.NewReader(body))
	if err != nil {
		return err
	}

	req.Header.Set("Content-Type", `text/xml; charset="utf-8"`)
	req.Header.Set("SOAPACTION", `"urn:schemas-upnp-org:service:AVTransport:1#`+action+`"`)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("upnp %s: %w", action, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return fmt.Errorf("upnp %s: %d %s", action, resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	return nil
}
