package media

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// TuneIn resolves TuneIn station IDs (as found in old presets and in the
// speakers' history: "/v1/playback/station/s84203") to stream URLs through
// TuneIn's public OPML interface. The Bose cloud used to do this; TouchHub
// asks TuneIn only when such a station is played.
type TuneIn struct {
	BaseURL string // default https://opml.radiotime.com
	Client  *http.Client
}

var tuneInID = regexp.MustCompile(`\b([sp]\d{2,10})\b`)

// TuneInStationID extracts the station ID from a TUNEIN location.
func TuneInStationID(location string) (string, bool) {
	m := tuneInID.FindStringSubmatch(location)
	if m == nil {
		return "", false
	}

	return m[1], true
}

// ErrTuneIn marks stations TuneIn cannot resolve.
var ErrTuneIn = errors.New("TuneIn has no stream for this station")

// TuneInStation is a resolved station.
type TuneInStation struct {
	Name      string
	StreamURL string
	ImageURL  string
	Codec     string
}

func (t *TuneIn) base() string {
	if t == nil || t.BaseURL == "" {
		return "https://opml.radiotime.com"
	}

	return strings.TrimSuffix(t.BaseURL, "/")
}

func (t *TuneIn) client() *http.Client {
	if t != nil && t.Client != nil {
		return t.Client
	}

	return &http.Client{Timeout: 10 * time.Second}
}

func (t *TuneIn) get(ctx context.Context, path string, q url.Values, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, t.base()+path+"?"+q.Encode(), nil)
	if err != nil {
		return err
	}

	req.Header.Set("User-Agent", "TouchHub")

	resp, err := t.client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("TuneIn: status %d", resp.StatusCode)
	}

	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(v)
}

// Resolve returns stream URL, name and logo of a station.
func (t *TuneIn) Resolve(ctx context.Context, id string) (TuneInStation, error) {
	var tune struct {
		Body []struct {
			Element   string `json:"element"`
			URL       string `json:"url"`
			MediaType string `json:"media_type"`
		} `json:"body"`
	}
	if err := t.get(ctx, "/Tune.ashx", url.Values{"id": {id}, "render": {"json"}, "formats": {"mp3,aac"}}, &tune); err != nil {
		return TuneInStation{}, err
	}

	var out TuneInStation

	for _, b := range tune.Body {
		if b.Element == "audio" && strings.HasPrefix(b.URL, "http") {
			out.StreamURL, out.Codec = b.URL, strings.ToUpper(b.MediaType)
			break
		}
	}

	if out.StreamURL == "" {
		return TuneInStation{}, fmt.Errorf("%w (%s)", ErrTuneIn, id)
	}

	var desc struct {
		Body []struct {
			Name string `json:"name"`
			Logo string `json:"logo"`
		} `json:"body"`
	}
	if err := t.get(ctx, "/Describe.ashx", url.Values{"id": {id}, "render": {"json"}}, &desc); err == nil && len(desc.Body) > 0 {
		out.Name, out.ImageURL = desc.Body[0].Name, desc.Body[0].Logo
	}

	return out, nil
}
