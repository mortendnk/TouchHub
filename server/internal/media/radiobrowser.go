package media

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mortendnk/touchhub/server/internal/store"
)

// RadioBrowser searches radio-browser.info. The server list is resolved via
// the DNS SRV record _api._tcp.radio-browser.info as the project asks
// clients to do; results are cached for a few minutes.
type RadioBrowser struct {
	// BaseURL pins one server (tests, or a self-hosted mirror). Empty means
	// resolve via DNS SRV.
	BaseURL string
	Client  *http.Client
	TTL     time.Duration // cache lifetime, default 10 minutes

	mu      sync.Mutex
	servers []string
	cache   map[string]cached
}

type cached struct {
	at   time.Time
	list []store.Station
}

// SearchQuery filters a station search. Empty fields are ignored.
type SearchQuery struct {
	Name    string `json:"name"`
	Country string `json:"country"` // ISO 3166-1 alpha-2, e.g. DE
	Tag     string `json:"tag"`
	Codec   string `json:"codec"`
	Limit   int    `json:"limit"`
}

type rbStation struct {
	UUID        string `json:"stationuuid"`
	Name        string `json:"name"`
	URL         string `json:"url"`
	URLResolved string `json:"url_resolved"`
	Homepage    string `json:"homepage"`
	Favicon     string `json:"favicon"`
	CountryCode string `json:"countrycode"`
	Tags        string `json:"tags"`
	Codec       string `json:"codec"`
	Bitrate     int    `json:"bitrate"`
	HLS         int    `json:"hls"`
	LastCheckOK int    `json:"lastcheckok"`
}

func (rb *RadioBrowser) client() *http.Client {
	if rb.Client != nil {
		return rb.Client
	}

	return &http.Client{Timeout: 10 * time.Second}
}

// serverList returns base URLs to try, in random order (the project asks
// clients to spread load).
func (rb *RadioBrowser) serverList(ctx context.Context) []string {
	if rb.BaseURL != "" {
		return []string{strings.TrimSuffix(rb.BaseURL, "/")}
	}

	rb.mu.Lock()
	defer rb.mu.Unlock()

	if len(rb.servers) == 0 {
		var r net.Resolver

		_, srvs, err := r.LookupSRV(ctx, "api", "tcp", "radio-browser.info")
		if err == nil {
			for _, s := range srvs {
				rb.servers = append(rb.servers, "https://"+strings.TrimSuffix(s.Target, "."))
			}
		}

		if len(rb.servers) == 0 {
			rb.servers = []string{"https://all.api.radio-browser.info"}
		}
	}

	out := append([]string(nil), rb.servers...)
	rand.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })

	return out
}

// Search returns matching, recently working stations ordered by popularity.
// The returned stations are not stored; IDs are derived from the stream URL
// so a later Upsert yields the same ID.
func (rb *RadioBrowser) Search(ctx context.Context, q SearchQuery) ([]store.Station, error) {
	if q.Limit <= 0 || q.Limit > 200 {
		q.Limit = 50
	}

	v := url.Values{}
	v.Set("hidebroken", "true")
	v.Set("order", "clickcount")
	v.Set("reverse", "true")
	v.Set("limit", strconv.Itoa(q.Limit))

	if q.Name != "" {
		v.Set("name", q.Name)
	}

	if q.Country != "" {
		v.Set("countrycode", strings.ToUpper(q.Country))
	}

	if q.Tag != "" {
		v.Set("tag", strings.ToLower(q.Tag))
	}

	if q.Codec != "" {
		v.Set("codec", q.Codec)
	}

	key := v.Encode()

	ttl := rb.TTL
	if ttl == 0 {
		ttl = 10 * time.Minute
	}

	rb.mu.Lock()
	if c, ok := rb.cache[key]; ok && time.Since(c.at) < ttl {
		rb.mu.Unlock()
		return c.list, nil
	}
	rb.mu.Unlock()

	var lastErr error

	for _, base := range rb.serverList(ctx) {
		list, err := rb.fetch(ctx, base+"/json/stations/search?"+key)
		if err != nil {
			lastErr = err
			continue
		}

		rb.mu.Lock()
		if rb.cache == nil {
			rb.cache = map[string]cached{}
		}

		rb.cache[key] = cached{at: time.Now(), list: list}
		rb.mu.Unlock()

		return list, nil
	}

	if lastErr == nil {
		lastErr = errors.New("no radio-browser server reachable")
	}

	return nil, lastErr
}

func (rb *RadioBrowser) fetch(ctx context.Context, u string) ([]store.Station, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("User-Agent", "TouchHub/1.0")

	resp, err := rb.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("radio-browser: status %d", resp.StatusCode)
	}

	var raw []rbStation
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, fmt.Errorf("radio-browser: %w", err)
	}

	out := make([]store.Station, 0, len(raw))
	seen := map[string]bool{}

	for _, r := range raw {
		stream := r.URLResolved
		if stream == "" {
			stream = r.URL
		}

		stream = strings.TrimSpace(stream)
		if stream == "" || seen[stream] {
			continue
		}

		seen[stream] = true

		out = append(out, store.Station{
			ID:        store.StationID(stream),
			Name:      strings.TrimSpace(r.Name),
			StreamURL: stream,
			ImageURL:  r.Favicon,
			Homepage:  r.Homepage,
			Country:   r.CountryCode,
			Tags:      r.Tags,
			Codec:     codecLabel(r.Codec, r.Bitrate),
			HLS:       r.HLS == 1,
			Source:    "radiobrowser",
		})
	}

	return out, nil
}

func codecLabel(codec string, bitrate int) string {
	if bitrate <= 0 {
		return codec
	}

	return fmt.Sprintf("%s %dk", codec, bitrate)
}
