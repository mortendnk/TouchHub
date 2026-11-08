package devices

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gesellix/bose-soundtouch/pkg/client"
)

// Range is a numeric setting with its limits.
type Range struct {
	Value int `json:"value"`
	Min   int `json:"min"`
	Max   int `json:"max"`
	Step  int `json:"step"`
}

// ProState holds the soundbar settings of products like the ST300. Each
// part is nil when the device does not offer it.
type ProState struct {
	AudioMode       string   `json:"audio_mode,omitempty"` // AUDIO_MODE_NORMAL, AUDIO_MODE_DIALOG, ...
	AudioModes      []string `json:"audio_modes,omitempty"`
	AVSyncDelay     *int     `json:"av_sync_delay,omitempty"` // video sync audio delay (ms)
	Bass            *Range   `json:"bass,omitempty"`
	Treble          *Range   `json:"treble,omitempty"`
	CenterLevel     *Range   `json:"center_level,omitempty"`
	RearLevel       *Range   `json:"rear_level,omitempty"`
	CECMode         string   `json:"cec_mode,omitempty"`
	HDMIAssignment  string   `json:"hdmi_assignment,omitempty"`
	RearSpeakers    *bool    `json:"rear_speakers,omitempty"`    // rear speakers connected
	BassModule      *bool    `json:"bass_module,omitempty"`      // subwoofer connected
	RebroadcastMode string   `json:"rebroadcast_mode,omitempty"` // SYNC_TO_ROOM, ...
}

// HasPro reports whether a profile has soundbar settings.
func (p ModelProfile) HasPro() bool {
	return p.Has(FeatureDSP) || p.Has(FeatureToneControl) || p.Has(FeatureLevels) || p.Has(FeatureCEC) || p.Has(FeatureHDMI)
}

// ReadPro reads all soundbar settings the profile announces. Failing parts
// are left out.
func ReadPro(ctx context.Context, ep Endpoint, c *client.Client, p ModelProfile, timeout time.Duration) *ProState {
	if !p.HasPro() {
		return nil
	}

	ps := &ProState{}

	if p.Has(FeatureDSP) {
		var x struct {
			Mode      string `xml:"audiomode,attr"`
			Delay     *int   `xml:"videosyncaudiodelay,attr"`
			Supported string `xml:"supportedaudiomodes,attr"`
		}
		if getXML(ctx, ep, "/audiodspcontrols", timeout, &x) == nil {
			ps.AudioMode, ps.AVSyncDelay = x.Mode, x.Delay
			if x.Supported != "" {
				ps.AudioModes = strings.Split(x.Supported, "|")
			}
		}
	}

	if p.Has(FeatureToneControl) {
		if t, err := c.GetAudioProductToneControls(); err == nil {
			ps.Bass = &Range{Value: t.Bass.Value, Min: t.Bass.MinValue, Max: t.Bass.MaxValue, Step: t.Bass.Step}
			ps.Treble = &Range{Value: t.Treble.Value, Min: t.Treble.MinValue, Max: t.Treble.MaxValue, Step: t.Treble.Step}
		}
	}

	if p.Has(FeatureLevels) {
		if l, err := c.GetAudioProductLevelControls(); err == nil {
			ps.CenterLevel = &Range{Value: l.FrontCenterSpeakerLevel.Value, Min: l.FrontCenterSpeakerLevel.MinValue,
				Max: l.FrontCenterSpeakerLevel.MaxValue, Step: l.FrontCenterSpeakerLevel.Step}
			ps.RearLevel = &Range{Value: l.RearSurroundSpeakersLevel.Value, Min: l.RearSurroundSpeakersLevel.MinValue,
				Max: l.RearSurroundSpeakersLevel.MaxValue, Step: l.RearSurroundSpeakersLevel.Step}
		}
	}

	if p.Has(FeatureCEC) {
		var x struct {
			Mode string `xml:"cecmode,attr"`
		}
		if getXML(ctx, ep, "/productcechdmicontrol", timeout, &x) == nil {
			ps.CECMode = x.Mode
		}
	}

	if p.Has(FeatureHDMI) {
		var x struct {
			Sel string `xml:"hdmiinputselection_01,attr"`
		}
		if getXML(ctx, ep, "/producthdmiassignmentcontrols", timeout, &x) == nil {
			ps.HDMIAssignment = x.Sel
		}
	}

	var spk struct {
		Rear struct {
			Available bool `xml:"available,attr"`
		} `xml:"rear"`
		Sub struct {
			Available bool `xml:"available,attr"`
		} `xml:"subwoofer01"`
	}
	if getXML(ctx, ep, "/audiospeakerattributeandsetting", timeout, &spk) == nil {
		ps.RearSpeakers, ps.BassModule = &spk.Rear.Available, &spk.Sub.Available
	}

	var rb struct {
		Mode string `xml:"mode,attr"`
	}
	if getXML(ctx, ep, "/rebroadcastlatencymode", timeout, &rb) == nil {
		ps.RebroadcastMode = rb.Mode
	}

	return ps
}

func getXML(ctx context.Context, ep Endpoint, path string, timeout time.Duration, v any) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+ep.HTTPAddr()+path, nil)
	if err != nil {
		return err
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: status %d", path, resp.StatusCode)
	}

	return xml.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(v)
}

// PostXML sends a raw XML body to a device endpoint (for settings the
// client library does not cover) and checks for HTTP 200.
func PostXML(ctx context.Context, ep Endpoint, path, body string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+ep.HTTPAddr()+path, strings.NewReader(body))
	if err != nil {
		return err
	}

	req.Header.Set("Content-Type", "application/xml")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	data, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode != http.StatusOK || strings.Contains(string(data), "<errors") {
		return fmt.Errorf("%s: device answered %d %s", path, resp.StatusCode, strings.TrimSpace(string(data)))
	}

	return nil
}
