package api

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/gesellix/bose-soundtouch/pkg/models"
	"github.com/go-chi/chi/v5"

	"github.com/mortendnk/touchhub/server/internal/cloudemu"
	"github.com/mortendnk/touchhub/server/internal/devices"
)

// Functions of the former Bose app that change a speaker for good. Each
// needs an explicit confirmation in the request.

// ---- stereo pair (SoundTouch 10) ----

// StereoRequest pairs this speaker (left) with another one (right).
type StereoRequest struct {
	Right string `json:"right"`
	Name  string `json:"name,omitempty"`
}

// StereoState is the pair a speaker belongs to.
type StereoState struct {
	Paired bool   `json:"paired"`
	Name   string `json:"name,omitempty"`
	Left   string `json:"left,omitempty"`
	Right  string `json:"right,omitempty"`
}

func (s *Server) getStereo(w http.ResponseWriter, r *http.Request) {
	c, err := s.Devices.Client(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, err)
		return
	}

	g, err := c.GetGroup()
	if err != nil || g == nil || g.IsEmpty() {
		writeJSON(w, http.StatusOK, StereoState{})
		return
	}

	out := StereoState{Paired: true, Name: g.Name}

	for _, role := range g.Roles.Roles {
		switch role.Role {
		case "LEFT":
			out.Left = role.DeviceID
		case "RIGHT":
			out.Right = role.DeviceID
		}
	}

	writeJSON(w, http.StatusOK, out)
}

func (s *Server) createStereo(w http.ResponseWriter, r *http.Request) {
	var req StereoRequest
	if !decodeBody(w, r, &req) {
		return
	}

	s.control(w, r, func(_ context.Context, id string, left devices.State) error {
		right, err := s.Devices.Get(req.Right)
		if err != nil {
			return err
		}

		if id == right.DeviceID {
			return fmt.Errorf("%w: a speaker cannot pair with itself", errBadRequest)
		}

		if !left.Profile.Has(devices.FeatureStereoPair) || !right.Profile.Has(devices.FeatureStereoPair) {
			return fmt.Errorf("%w: stereo pairs need two SoundTouch 10", errBadRequest)
		}

		c, err := s.Devices.Client(id)
		if err != nil {
			return err
		}

		name := firstNonEmpty(req.Name, left.Name+" + "+right.Name)
		_, err = c.AddGroup(&models.Group{
			Name: name, MasterDeviceID: id,
			Roles: models.GroupRoles{Roles: []models.GroupRole{
				{DeviceID: id, Role: "LEFT", IPAddress: left.Host},
				{DeviceID: right.DeviceID, Role: "RIGHT", IPAddress: right.Host},
			}},
		})

		return err
	})
}

func (s *Server) deleteStereo(w http.ResponseWriter, r *http.Request) {
	s.control(w, r, func(_ context.Context, id string, _ devices.State) error {
		c, err := s.Devices.Client(id)
		if err != nil {
			return err
		}

		return c.RemoveGroup()
	})
}

// ---- Wi-Fi of a configured speaker ----

// WiFiRequest adds a Wi-Fi network to the speaker. The speaker keeps its
// other networks; with a wrong password it stays on the old one.
type WiFiRequest struct {
	SSID     string `json:"ssid"`
	Password string `json:"password"`
	Security string `json:"security,omitempty"` // default wpa_or_wpa2
	Confirm  bool   `json:"confirm"`
}

func (s *Server) setWiFi(w http.ResponseWriter, r *http.Request) {
	var req WiFiRequest
	if !decodeBody(w, r, &req) {
		return
	}

	ssid := strings.TrimSpace(req.SSID)
	if ssid == "" || len(ssid) > 32 || len(req.Password) > 63 {
		writeError(w, http.StatusBadRequest, errors.New("ssid must have 1 to 32 characters, the password at most 63"))
		return
	}

	if !req.Confirm {
		writeError(w, http.StatusBadRequest, errors.New("confirm must be true: the speaker may leave the network"))
		return
	}

	sec := req.Security
	if sec == "" {
		sec = "wpa_or_wpa2"
	}

	if !slices.Contains([]string{"none", "wep", "wpa_or_wpa2", "wpa2"}, sec) {
		writeError(w, http.StatusBadRequest, errors.New("security must be none, wep, wpa_or_wpa2 or wpa2"))
		return
	}

	id := chi.URLParam(r, "id")

	ep, err := s.Devices.Endpoint(id)
	if err != nil {
		writeErr(w, err)
		return
	}

	s.Devices.Touch(id)

	// A speaker on its cable does not take a Wi-Fi profile: tried on an ST20
	// and an ST30, both kept blinking without the cable. Only the speaker's
	// own setup network (the app's Wi-Fi setup) works then.
	if devices.Wired(r.Context(), ep, 4*time.Second) {
		writeError(w, http.StatusConflict, errors.New("the speaker is connected by cable and does not take Wi-Fi this way; use the app's Wi-Fi setup (the speaker's own setup network)"))
		return
	}

	body := fmt.Sprintf(`<AddWirelessProfile timeout="30"><profile ssid="%s" password="%s" securityType="%s"></profile></AddWirelessProfile>`,
		xmlAttr(ssid), xmlAttr(req.Password), sec)

	// The password is not logged.
	s.logger().Warn("wifi profile sent", "device", id, "ssid", ssid, "remote", clientAddr(r))

	err = devices.PostXML(r.Context(), ep, "/addWirelessProfile", body, 40*time.Second)

	var ne net.Error

	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, WiFiResult{Status: "joined"})
	case errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()):
		// No answer: the speaker is switching networks.
		s.logger().Info("wifi profile: no answer from the speaker, switching networks", "device", id)
		writeJSON(w, http.StatusAccepted, WiFiResult{Status: "no_answer"})
	default:
		writeErr(w, err)
	}
}

// WiFiResult tells how the speaker took the new network: joined, or no
// answer because it is switching networks.
type WiFiResult struct {
	Status string `json:"status"`
}

func xmlAttr(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&apos;")
	return r.Replace(s)
}

// ---- factory reset ----

// FactoryResetRequest needs the speaker's exact name as confirmation.
type FactoryResetRequest struct {
	ConfirmName string `json:"confirm_name"`
}

func (s *Server) factoryReset(w http.ResponseWriter, r *http.Request) {
	var req FactoryResetRequest
	if !decodeBody(w, r, &req) {
		return
	}

	id := chi.URLParam(r, "id")

	st, err := s.Devices.Get(id)
	if err != nil {
		writeErr(w, err)
		return
	}

	if strings.TrimSpace(req.ConfirmName) != st.Name {
		writeError(w, http.StatusBadRequest, fmt.Errorf("confirm_name must be the speaker's name %q", st.Name))
		return
	}

	ep, err := s.Devices.Endpoint(id)
	if err != nil {
		writeErr(w, err)
		return
	}

	// Presets and settings first, so they can be restored afterwards.
	backupID := int64(0)
	if s.Engine != nil {
		if backupID, err = s.Engine.BackupNow(r.Context(), ep, id, "pre-factory-reset"); err != nil {
			writeError(w, http.StatusBadGateway, fmt.Errorf("backup before reset failed, nothing was reset: %w", err))
			return
		}
	}

	s.logger().Warn("factory reset", "device", id, "name", st.Name, "backup", backupID, "remote", clientAddr(r))

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	req2, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+ep.HTTPAddr()+"/factoryDefault", nil)

	resp, err := http.DefaultClient.Do(req2)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}

	_ = resp.Body.Close()

	if resp.StatusCode >= 300 {
		writeError(w, http.StatusBadGateway, fmt.Errorf("speaker answered %d", resp.StatusCode))
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "backup_id": backupID,
		"next": "The speaker restarts in setup mode. Set it up again (app: Wi-Fi setup), then migrate it and restore presets from backup " + fmt.Sprint(backupID) + ".",
	})
}

// ---- firmware approval (checkpoint 3) ----

// FirmwareState lists firmware files and approvals.
type FirmwareState struct {
	Dir       string            `json:"dir"`
	Files     []string          `json:"files"`
	Approvals []FirmwareApprove `json:"approvals"`
}

// FirmwareApprove is one approval.
type FirmwareApprove struct {
	DeviceID   string     `json:"device_id"`
	File       string     `json:"file"`
	ApprovedBy string     `json:"approved_by"`
	ApprovedAt time.Time  `json:"approved_at"`
	ServedAt   *time.Time `json:"served_at,omitempty"`
}

func (s *Server) firmwareState(w http.ResponseWriter, r *http.Request) {
	out := FirmwareState{Dir: s.FirmwareDir, Files: []string{}, Approvals: []FirmwareApprove{}}

	if entries, err := os.ReadDir(s.FirmwareDir); err == nil {
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".stu") {
				out.Files = append(out.Files, e.Name())
			}
		}
	}

	rows, err := s.Store.DB.QueryContext(r.Context(), "SELECT device_id, file, approved_by, approved_at, served_at FROM firmware_optin ORDER BY approved_at")
	if err != nil {
		writeErr(w, err)
		return
	}
	defer rows.Close()

	for rows.Next() {
		var a FirmwareApprove
		if err := rows.Scan(&a.DeviceID, &a.File, &a.ApprovedBy, &a.ApprovedAt, &a.ServedAt); err == nil {
			out.Approvals = append(out.Approvals, a)
		}
	}

	writeJSON(w, http.StatusOK, out)
}

// FirmwareApproveRequest must carry the confirmation text.
type FirmwareApproveRequest struct {
	DeviceID string `json:"device_id"`
	File     string `json:"file"`
	Confirm  string `json:"confirm"` // must be "UPDATE"
}

func (s *Server) firmwareApprove(w http.ResponseWriter, r *http.Request) {
	var req FirmwareApproveRequest
	if !decodeBody(w, r, &req) {
		return
	}

	if req.Confirm != "UPDATE" {
		writeError(w, http.StatusBadRequest, errors.New(`confirm must be "UPDATE": a firmware update cannot be undone`))
		return
	}

	if _, err := s.Devices.Get(req.DeviceID); err != nil {
		writeErr(w, err)
		return
	}

	if err := cloudemu.ApproveFirmware(r.Context(), s.Store, s.FirmwareDir, req.DeviceID, req.File, "web:"+clientAddr(r)); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	s.logger().Warn("firmware approved", "device", req.DeviceID, "file", req.File, "remote", clientAddr(r))
	s.firmwareState(w, r)
}

func (s *Server) firmwareRevoke(w http.ResponseWriter, r *http.Request) {
	if err := cloudemu.RevokeFirmware(r.Context(), s.Store, chi.URLParam(r, "id")); err != nil {
		writeErr(w, err)
		return
	}

	s.firmwareState(w, r)
}
