// Package media holds radio search, the stream proxy, preset storage and
// helpers to understand presets created by other servers.
package media

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strings"

	"github.com/gesellix/bose-soundtouch/pkg/models"

	"github.com/mortendnk/touchhub/server/internal/store"
)

// ResolvedStation is what we could learn about a preset's radio station.
type ResolvedStation struct {
	Name      string `json:"name,omitempty"`
	StreamURL string `json:"stream_url,omitempty"`
	ImageURL  string `json:"image_url,omitempty"`
	Via       string `json:"via,omitempty"` // host of the foreign server, if any
}

// ResolveForeignStation extracts station data from a LOCAL_INTERNET_RADIO
// location that points at a community "orion" style server. These servers
// encode the station as base64 JSON in a "data" query parameter, e.g.
//
//	http://soundploy.gmuth.de/v2/orion/station?data=eyJuYW1lIjoi...
//
// ok is false when the location carries no decodable station.
func ResolveForeignStation(location string) (ResolvedStation, bool) {
	u, err := url.Parse(location)
	if err != nil {
		return ResolvedStation{}, false
	}

	data := u.Query().Get("data")
	if data == "" {
		return ResolvedStation{}, false
	}

	raw, err := decodeBase64Loose(data)
	if err != nil {
		return ResolvedStation{}, false
	}

	var payload struct {
		Name      string `json:"name"`
		StreamURL string `json:"streamUrl"`
		ImageURL  string `json:"imageUrl"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil || payload.StreamURL == "" {
		return ResolvedStation{}, false
	}

	return ResolvedStation{
		Name:      strings.TrimSpace(payload.Name),
		StreamURL: strings.TrimSpace(payload.StreamURL),
		ImageURL:  strings.TrimSpace(payload.ImageURL),
		Via:       u.Hostname(),
	}, true
}

func decodeBase64Loose(s string) ([]byte, error) {
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.URLEncoding, base64.RawStdEncoding, base64.RawURLEncoding} {
		if b, err := enc.DecodeString(s); err == nil {
			return b, nil
		}
	}

	return base64.StdEncoding.DecodeString(s)
}

// OrionPath is where the BMX orion adapter (LOCAL_INTERNET_RADIO) is served.
const OrionPath = "/core02/svc-bmx-adapter-orion/prod/orion/station"

// StreamURL is the stream proxy URL TouchHub hands to speakers.
func StreamURL(base, stationID string) string {
	return strings.TrimSuffix(base, "/") + "/stream/" + stationID
}

// StationIDFromStream returns the station ID if streamURL is a TouchHub
// stream proxy URL (".../stream/<id>").
func StationIDFromStream(streamURL string) (string, bool) {
	u, err := url.Parse(streamURL)
	if err != nil {
		return "", false
	}

	dir, id, ok := strings.Cut(strings.TrimPrefix(u.Path, "/"), "/")
	if !ok || dir != "stream" || id == "" || strings.Contains(id, "/") {
		return "", false
	}

	return id, true
}

// OrionLocation builds the preset location for a station. The speaker
// resolves it through TouchHub's orion adapter and then plays the stream
// proxy URL, never a foreign host.
func OrionLocation(base, stationID, name, imageURL string) string {
	payload, _ := json.Marshal(map[string]string{
		"name":      name,
		"streamUrl": StreamURL(base, stationID),
		"imageUrl":  imageURL,
	})

	return strings.TrimSuffix(base, "/") + OrionPath + "?data=" + url.QueryEscape(base64.StdEncoding.EncodeToString(payload))
}

// StationContentItem is the LOCAL_INTERNET_RADIO content item that makes a
// speaker play st through TouchHub (for presets and for direct play).
func StationContentItem(base string, st store.Station) *models.ContentItem {
	return &models.ContentItem{
		Source: "LOCAL_INTERNET_RADIO", Type: "stationurl", ItemName: st.Name, ContainerArt: st.ImageURL, IsPresetable: true,
		Location: OrionLocation(base, st.ID, st.Name, st.ImageURL),
	}
}
