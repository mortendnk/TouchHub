package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/mortendnk/touchhub/server/internal/devices"
)

// Soundbar settings (ST300 and similar). Every change is read back; if the
// device silently keeps its old value the request fails with 502.

var (
	cecModePattern  = regexp.MustCompile(`^CEC_MODE_[A-Z0-9_]+$`)
	hdmiSelPattern  = regexp.MustCompile(`^HDMI_IN_BUTTON_[A-Z0-9_]+$`)
	errNoProSetting = fmt.Errorf("%w: the device does not offer this setting", errBadRequest)
	// Also catches CLI flags given after the device argument, which the
	// CLI library treats as plain arguments.
	errNothingToChange = errors.New("nothing to change: give at least one setting (CLI: options go before the device)")
)

// AudioRequest sets the DSP audio mode (dialog mode) and/or the AV sync delay.
type AudioRequest struct {
	AudioMode   string `json:"audio_mode,omitempty"`
	AVSyncDelay *int   `json:"av_sync_delay,omitempty"`
}

func (s *Server) setAudio(w http.ResponseWriter, r *http.Request) {
	var req AudioRequest
	if !decodeBody(w, r, &req) {
		return
	}

	if req.AudioMode == "" && req.AVSyncDelay == nil {
		writeError(w, http.StatusBadRequest, errNothingToChange)
		return
	}

	s.proControl(w, r, func(ctx context.Context, ep devices.Endpoint, p *devices.ProState) (func(*devices.ProState) bool, error) {
		if !s.has(r, devices.FeatureDSP) {
			return nil, errNoProSetting
		}

		mode := p.AudioMode
		if req.AudioMode != "" {
			if len(p.AudioModes) > 0 && !slices.Contains(p.AudioModes, req.AudioMode) {
				return nil, fmt.Errorf("%w: audio mode must be one of %v", errBadRequest, p.AudioModes)
			}

			mode = req.AudioMode
		}

		delay := 0
		if p.AVSyncDelay != nil {
			delay = *p.AVSyncDelay
		}

		if req.AVSyncDelay != nil {
			if *req.AVSyncDelay < 0 || *req.AVSyncDelay > 1000 {
				return nil, fmt.Errorf("%w: av_sync_delay must be 0 to 1000", errBadRequest)
			}

			delay = *req.AVSyncDelay
		}

		body := fmt.Sprintf(`<audiodspcontrols audiomode="%s" videosyncaudiodelay="%d" />`, mode, delay)
		if err := devices.PostXML(ctx, ep, "/audiodspcontrols", body, s.timeout()); err != nil {
			return nil, err
		}

		return func(n *devices.ProState) bool {
			return n.AudioMode == mode && (n.AVSyncDelay == nil || *n.AVSyncDelay == delay)
		}, nil
	})
}

// ToneRequest sets bass and/or treble of products with tone controls.
type ToneRequest struct {
	Bass   *int `json:"bass,omitempty"`
	Treble *int `json:"treble,omitempty"`
}

func (s *Server) setTone(w http.ResponseWriter, r *http.Request) {
	var req ToneRequest
	if !decodeBody(w, r, &req) {
		return
	}

	if req.Bass == nil && req.Treble == nil {
		writeError(w, http.StatusBadRequest, errNothingToChange)
		return
	}

	s.proControl(w, r, func(_ context.Context, ep devices.Endpoint, p *devices.ProState) (func(*devices.ProState) bool, error) {
		if p.Bass == nil || p.Treble == nil {
			return nil, errNoProSetting
		}

		var bass, treble *int
		if req.Bass != nil {
			v := snap(*req.Bass, *p.Bass)
			bass = &v
		}

		if req.Treble != nil {
			v := snap(*req.Treble, *p.Treble)
			treble = &v
		}

		if err := ep.Client(s.timeout()).SetAudioProductToneControls(bass, treble); err != nil {
			return nil, err
		}

		return func(n *devices.ProState) bool {
			return n.Bass != nil && n.Treble != nil && (bass == nil || n.Bass.Value == *bass) && (treble == nil || n.Treble.Value == *treble)
		}, nil
	})
}

// LevelsRequest sets the center and/or rear speaker levels.
type LevelsRequest struct {
	Center *int `json:"center,omitempty"`
	Rear   *int `json:"rear,omitempty"`
}

func (s *Server) setLevels(w http.ResponseWriter, r *http.Request) {
	var req LevelsRequest
	if !decodeBody(w, r, &req) {
		return
	}

	if req.Center == nil && req.Rear == nil {
		writeError(w, http.StatusBadRequest, errNothingToChange)
		return
	}

	s.proControl(w, r, func(_ context.Context, ep devices.Endpoint, p *devices.ProState) (func(*devices.ProState) bool, error) {
		if p.CenterLevel == nil || p.RearLevel == nil {
			return nil, errNoProSetting
		}

		var center, rear *int
		if req.Center != nil {
			v := snap(*req.Center, *p.CenterLevel)
			center = &v
		}

		if req.Rear != nil {
			v := snap(*req.Rear, *p.RearLevel)
			rear = &v
		}

		if err := ep.Client(s.timeout()).SetAudioProductLevelControls(center, rear); err != nil {
			return nil, err
		}

		return func(n *devices.ProState) bool {
			return n.CenterLevel != nil && n.RearLevel != nil && (center == nil || n.CenterLevel.Value == *center) &&
				(rear == nil || n.RearLevel.Value == *rear)
		}, nil
	})
}

func (s *Server) setCEC(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Mode string `json:"mode"`
	}
	if !decodeBody(w, r, &req) {
		return
	}

	s.proControl(w, r, func(ctx context.Context, ep devices.Endpoint, _ *devices.ProState) (func(*devices.ProState) bool, error) {
		if !s.has(r, devices.FeatureCEC) {
			return nil, errNoProSetting
		}

		if !cecModePattern.MatchString(req.Mode) {
			return nil, fmt.Errorf("%w: mode must look like CEC_MODE_ON, CEC_MODE_OFF or CEC_MODE_ALTERNATE", errBadRequest)
		}

		if err := devices.PostXML(ctx, ep, "/productcechdmicontrol", fmt.Sprintf(`<productcechdmicontrol cecmode="%s" />`, req.Mode), s.timeout()); err != nil {
			return nil, err
		}

		return func(n *devices.ProState) bool { return n.CECMode == req.Mode }, nil
	})
}

func (s *Server) setHDMI(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Assignment string `json:"assignment"`
	}
	if !decodeBody(w, r, &req) {
		return
	}

	s.proControl(w, r, func(ctx context.Context, ep devices.Endpoint, _ *devices.ProState) (func(*devices.ProState) bool, error) {
		if !s.has(r, devices.FeatureHDMI) {
			return nil, errNoProSetting
		}

		if !hdmiSelPattern.MatchString(req.Assignment) {
			return nil, fmt.Errorf("%w: assignment must look like HDMI_IN_BUTTON_NONE", errBadRequest)
		}

		body := fmt.Sprintf(`<producthdmiassignmentcontrols hdmiinputselection_01="%s" />`, req.Assignment)
		if err := devices.PostXML(ctx, ep, "/producthdmiassignmentcontrols", body, s.timeout()); err != nil {
			return nil, err
		}

		return func(n *devices.ProState) bool { return n.HDMIAssignment == req.Assignment }, nil
	})
}

// proControl runs a soundbar change and confirms it by reading back.
func (s *Server) proControl(w http.ResponseWriter, r *http.Request,
	fn func(ctx context.Context, ep devices.Endpoint, p *devices.ProState) (func(*devices.ProState) bool, error),
) {
	id := chi.URLParam(r, "id")

	st, err := s.Devices.RefreshNow(r.Context(), id)
	if err != nil {
		writeErr(w, err)
		return
	}

	if st.Pro == nil {
		writeErr(w, errNoProSetting)
		return
	}

	ep, err := s.Devices.Endpoint(id)
	if err != nil {
		writeErr(w, err)
		return
	}

	s.logger().Info("control", "device", id, "name", st.Name, "action", r.URL.Path, "remote", clientAddr(r), "agent", r.UserAgent())

	check, err := fn(r.Context(), ep, st.Pro)
	if err != nil {
		writeErr(w, err)
		return
	}

	st, err = s.Devices.RefreshNow(r.Context(), id)
	if err != nil {
		writeErr(w, err)
		return
	}

	if st.Pro == nil || !check(st.Pro) {
		writeError(w, http.StatusBadGateway, fmt.Errorf("the device did not apply the setting"))
		return
	}

	writeJSON(w, http.StatusOK, st)
}

func (s *Server) has(r *http.Request, f devices.Feature) bool {
	st, err := s.Devices.Get(chi.URLParam(r, "id"))
	return err == nil && st.Profile.Has(f)
}

// snap clamps v into the range and rounds it to the range's step.
func snap(v int, rg devices.Range) int {
	v = max(rg.Min, min(rg.Max, v))
	if rg.Step > 1 {
		off := v - rg.Min
		v = rg.Min + (off+rg.Step/2)/rg.Step*rg.Step
		v = min(rg.Max, v)
	}

	return v
}

func (s *Server) timeout() time.Duration { return 5 * time.Second }
