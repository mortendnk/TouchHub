package devices

import (
	"net/url"
	"strings"
)

// MargeState says where a device's cloud configuration points.
type MargeState string

// Marge states as shown in health and migration views.
const (
	MargeBose     MargeState = "bose"     // factory Bose cloud (dead since 2026-05-06)
	MargeTouchHub MargeState = "touchhub" // points at this server
	MargeForeign  MargeState = "foreign"  // some other server, e.g. a community service
	MargeNone     MargeState = "none"     // empty or unparsable
)

// ClassifyMarge classifies a marge URL. ownBases are the URL prefixes this
// TouchHub instance is reachable under (any scheme/host/port match counts).
func ClassifyMarge(margeURL string, ownBases ...string) MargeState {
	margeURL = strings.TrimSpace(margeURL)
	if margeURL == "" {
		return MargeNone
	}

	u, err := url.Parse(margeURL)
	if err != nil || u.Host == "" {
		return MargeNone
	}

	host := strings.ToLower(u.Hostname())

	for _, base := range ownBases {
		b, err := url.Parse(base)
		if err != nil || b.Host == "" {
			continue
		}

		if strings.EqualFold(b.Host, u.Host) {
			return MargeTouchHub
		}
	}

	if host == "bose.com" || strings.HasSuffix(host, ".bose.com") || strings.HasSuffix(host, ".bose.io") {
		return MargeBose
	}

	return MargeForeign
}
