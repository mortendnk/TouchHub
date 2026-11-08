package library

import (
	"bufio"
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Server is a DLNA/UPnP media server found on the network.
type Server struct {
	ID          string `json:"id"` // "dlna:<UDN>"
	Name        string `json:"name"`
	Location    string `json:"-"`
	ControlURL  string `json:"-"`
	Description string `json:"description,omitempty"`
}

const mediaServerST = "urn:schemas-upnp-org:device:MediaServer:1"

// SearchServers sends an SSDP M-SEARCH for media servers and reads the
// description of every answer.
func SearchServers(ctx context.Context, wait time.Duration) ([]Server, error) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero})
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()

	msg := "M-SEARCH * HTTP/1.1\r\nHOST: 239.255.255.250:1900\r\nMAN: \"ssdp:discover\"\r\nMX: 2\r\nST: " + mediaServerST + "\r\n\r\n"
	dst := &net.UDPAddr{IP: net.IPv4(239, 255, 255, 250), Port: 1900}

	for range 2 {
		if _, err := conn.WriteToUDP([]byte(msg), dst); err != nil {
			return nil, err
		}
	}

	_ = conn.SetReadDeadline(time.Now().Add(wait))

	locations := map[string]bool{}
	buf := make([]byte, 4096)

	for {
		n, _, err := conn.ReadFromUDP(buf)
		if err != nil {
			break
		}

		resp, err := http.ReadResponse(bufio.NewReader(bytes.NewReader(buf[:n])), nil)
		if err != nil {
			continue
		}

		if loc := resp.Header.Get("Location"); loc != "" {
			locations[loc] = true
		}

		_ = resp.Body.Close()
	}

	var out []Server

	seen := map[string]bool{}

	for loc := range locations {
		s, err := DescribeServer(ctx, loc)
		if err != nil || seen[s.ID] {
			continue
		}

		seen[s.ID] = true
		out = append(out, s)
	}

	return out, nil
}

// DescribeServer reads a device description and finds its ContentDirectory.
func DescribeServer(ctx context.Context, location string) (Server, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, location, nil)
	if err != nil {
		return Server{}, err
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return Server{}, err
	}
	defer resp.Body.Close()

	type service struct {
		Type       string `xml:"serviceType"`
		ControlURL string `xml:"controlURL"`
	}

	type device struct {
		Type     string    `xml:"deviceType"`
		Name     string    `xml:"friendlyName"`
		Model    string    `xml:"modelName"`
		UDN      string    `xml:"UDN"`
		Services []service `xml:"serviceList>service"`
		Devices  []device  `xml:"deviceList>device"`
	}

	var desc struct {
		URLBase string `xml:"URLBase"`
		Device  device `xml:"device"`
	}
	if err := xml.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&desc); err != nil {
		return Server{}, fmt.Errorf("description %s: %w", location, err)
	}

	base, err := url.Parse(location)
	if err != nil {
		return Server{}, err
	}

	if desc.URLBase != "" {
		if b, err := url.Parse(desc.URLBase); err == nil {
			base = b
		}
	}

	var find func(d device) (Server, bool)
	find = func(d device) (Server, bool) {
		for _, s := range d.Services {
			if strings.Contains(s.Type, "ContentDirectory") {
				ctl, err := base.Parse(s.ControlURL)
				if err != nil {
					continue
				}

				return Server{ID: "dlna:" + strings.TrimPrefix(d.UDN, "uuid:"), Name: d.Name, Location: location, ControlURL: ctl.String(), Description: d.Model}, true
			}
		}

		for _, c := range d.Devices {
			if s, ok := find(c); ok {
				return s, true
			}
		}

		return Server{}, false
	}

	s, ok := find(desc.Device)
	if !ok {
		return Server{}, fmt.Errorf("%s offers no ContentDirectory", location)
	}

	return s, nil
}

// Browse lists the children of object id ("0" is the root).
func (s Server) Browse(ctx context.Context, id string) ([]Item, error) {
	if id == "" {
		id = "0"
	}

	inner := "<ObjectID>" + xmlEsc(id) + "</ObjectID><BrowseFlag>BrowseDirectChildren</BrowseFlag><Filter>*</Filter>" +
		"<StartingIndex>0</StartingIndex><RequestedCount>1000</RequestedCount><SortCriteria></SortCriteria>"
	body := `<?xml version="1.0" encoding="utf-8"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body>` +
		`<u:Browse xmlns:u="urn:schemas-upnp-org:service:ContentDirectory:1">` + inner + `</u:Browse></s:Body></s:Envelope>`

	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.ControlURL, strings.NewReader(body))
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", `text/xml; charset="utf-8"`)
	req.Header.Set("SOAPACTION", `"urn:schemas-upnp-org:service:ContentDirectory:1#Browse"`)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("%s: browse %q: status %d", s.Name, id, resp.StatusCode)
	}

	var env struct {
		Result string `xml:"Body>BrowseResponse>Result"`
	}
	if err := xml.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&env); err != nil {
		return nil, fmt.Errorf("%s: browse answer: %w", s.Name, err)
	}

	return parseDIDL(env.Result)
}

func parseDIDL(raw string) ([]Item, error) {
	type res struct {
		Protocol string `xml:"protocolInfo,attr"`
		URL      string `xml:",chardata"`
	}

	type obj struct {
		ID      string `xml:"id,attr"`
		Title   string `xml:"title"`
		Artist  string `xml:"artist"`
		Creator string `xml:"creator"`
		Album   string `xml:"album"`
		Class   string `xml:"class"`
		Res     []res  `xml:"res"`
	}

	var d struct {
		Containers []obj `xml:"container"`
		Items      []obj `xml:"item"`
	}
	if err := xml.Unmarshal([]byte(raw), &d); err != nil {
		return nil, fmt.Errorf("DIDL: %w", err)
	}

	out := []Item{}

	for _, c := range d.Containers {
		out = append(out, Item{ID: c.ID, Title: c.Title, Container: true})
	}

	for _, it := range d.Items {
		if !strings.Contains(it.Class, "audioItem") && it.Class != "" {
			continue // pictures and videos
		}

		for _, r := range it.Res {
			u := strings.TrimSpace(r.URL)
			if !strings.HasPrefix(u, "http://") {
				continue
			}

			mime := ""
			if p := strings.Split(r.Protocol, ":"); len(p) >= 3 {
				mime = p[2]
			}

			out = append(out, Item{ID: it.ID, Title: it.Title, Artist: firstNonBlank(it.Artist, it.Creator), Album: it.Album, Mime: mime, URL: u})

			break
		}
	}

	return out, nil
}

func firstNonBlank(v ...string) string {
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}

	return ""
}

func xmlEsc(s string) string {
	var b strings.Builder

	_ = xml.EscapeText(&b, []byte(s))

	return b.String()
}
