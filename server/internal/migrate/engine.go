package migrate

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/gesellix/bose-soundtouch/pkg/models"

	"github.com/mortendnk/touchhub/server/internal/cloudemu"
	"github.com/mortendnk/touchhub/server/internal/devices"
	"github.com/mortendnk/touchhub/server/internal/media"
	"github.com/mortendnk/touchhub/server/internal/store"
)

// Method is how URLs get onto a device.
type Method string

// Methods in order of preference.
const (
	MethodAuto   Method = ""
	MethodTelnet Method = "telnet"
	MethodSSH    Method = "ssh"
	MethodUSB    Method = "usb"
)

// Run statuses.
const (
	StatusSucceeded        = "succeeded"
	StatusFailed           = "failed"
	StatusNeedsUSB         = "needs_usb"
	StatusFirmwareTooOld   = "firmware_update_required"
	StatusVerifyIncomplete = "verify_incomplete"
)

// Engine runs scans, migrations, verifications and reverts.
type Engine struct {
	Store     *store.Store
	BaseURL   string // TouchHub public URL handed to speakers
	BackupDir string
	Log       *slog.Logger

	HTTPTimeout   time.Duration // per device request (default 5s)
	ProbeTimeout  time.Duration // port probes (default 2s)
	RebootGrace   time.Duration // wait before polling after reboot (default 8s)
	RebootTimeout time.Duration // max wait for the device to come back (default 3m)
	PollInterval  time.Duration // default 3s
	PlayTimeout   time.Duration // radio check (default 20s)
	// PairSettle is the wait after pairing before presets are written: a
	// freshly paired speaker loads the account's presets from the cloud and
	// would overwrite anything stored earlier (default 8s).
	PairSettle time.Duration
}

func (e *Engine) defaults() {
	if e.HTTPTimeout == 0 {
		e.HTTPTimeout = 5 * time.Second
	}

	if e.ProbeTimeout == 0 {
		e.ProbeTimeout = 2 * time.Second
	}

	if e.RebootGrace == 0 {
		e.RebootGrace = 8 * time.Second
	}

	if e.RebootTimeout == 0 {
		e.RebootTimeout = 3 * time.Minute
	}

	if e.PollInterval == 0 {
		e.PollInterval = 3 * time.Second
	}

	if e.PlayTimeout == 0 {
		e.PlayTimeout = 20 * time.Second
	}

	if e.PairSettle == 0 {
		e.PairSettle = 8 * time.Second
	}

	if e.Log == nil {
		e.Log = slog.Default()
	}
}

// Target is the URL set for this TouchHub.
func (e *Engine) Target() URLs { return cloudemu.URLsFor(e.BaseURL) }

// ScanResult describes a device before any change.
type ScanResult struct {
	Report      *devices.Report    `json:"report"`
	URLs        URLs               `json:"urls"`
	URLSource   string             `json:"url_source"`
	State       devices.MargeState `json:"state"`
	Methods     []Method           `json:"methods"`
	Recommended Method             `json:"recommended"`
	FirmwareOK  bool               `json:"firmware_ok"`
	Notes       []string           `json:"notes,omitempty"`
}

// Scan inspects a device read-only and decides the migration method.
func (e *Engine) Scan(ctx context.Context, ep devices.Endpoint) (*ScanResult, error) {
	e.defaults()

	rep, err := devices.Inspect(ctx, ep, devices.InspectOptions{Timeout: e.HTTPTimeout, PortTimeout: e.ProbeTimeout, OwnBases: []string{e.BaseURL}})
	if err != nil {
		return nil, err
	}

	r := &ScanResult{Report: rep, State: rep.MargeState, FirmwareOK: rep.FirmwareOK, URLSource: "unknown"}

	var log strings.Builder

	if rep.Telnet {
		if t, err := openTelnet(ep.Host, ep.TelnetPort, &log); err == nil {
			u, rerr := t.readURLs()
			t.close()

			switch {
			case rerr == nil:
				r.URLs, r.URLSource = u, "telnet"
				r.Methods = append(r.Methods, MethodTelnet)
			case errors.Is(rerr, ErrTelnetUnsupported):
				r.Notes = append(r.Notes, "telnet 17000 is open but this firmware rejects the configuration commands")
			default:
				r.Notes = append(r.Notes, "telnet 17000 read failed: "+rerr.Error())
			}
		} else {
			r.Notes = append(r.Notes, "telnet 17000 connect failed: "+err.Error())
		}
	}

	if rep.SSH {
		if s, err := openSSH(ep.Host, ep.SSHPort, &log); err == nil {
			cfg, rerr := s.readCfg()
			s.close()

			if rerr == nil {
				if u, ok := ParseCfg(cfg); ok && r.URLSource == "unknown" {
					r.URLs, r.URLSource = u, "ssh"
				}

				r.Methods = append(r.Methods, MethodSSH)
			} else {
				r.Notes = append(r.Notes, "ssh read failed: "+rerr.Error())
			}
		} else {
			r.Notes = append(r.Notes, "ssh login failed: "+err.Error())
		}
	}

	if r.URLSource == "unknown" {
		r.URLs.Marge = rep.MargeURL
	}

	if len(r.Methods) > 0 {
		r.Recommended = r.Methods[0]
	} else {
		r.Recommended = MethodUSB
	}

	if !r.FirmwareOK {
		r.Notes = append(r.Notes, fmt.Sprintf("firmware %s is older than 27.0.6; update first (needs explicit approval)", rep.Firmware))
	}

	return r, nil
}

// MigrateOptions tunes Migrate.
type MigrateOptions struct {
	Method           Method `json:"method,omitempty"` // empty: automatic
	AllowOldFirmware bool   `json:"allow_old_firmware"`
	ImportPresets    bool   `json:"import_presets"` // re-point foreign or Bose radio presets at TouchHub
	PlayTest         bool   `json:"play_test"`      // play preset 1 during verification
	PersistSSH       bool   `json:"persist_ssh"`    // keep remote_services after a USB migration
}

// UnmarshalJSON starts from DefaultMigrateOptions, so API clients only send
// what they want to change.
func (o *MigrateOptions) UnmarshalJSON(data []byte) error {
	type plain MigrateOptions

	v := plain(DefaultMigrateOptions())
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}

	*o = MigrateOptions(v)

	return nil
}

// DefaultMigrateOptions is what the wizard uses.
func DefaultMigrateOptions() MigrateOptions {
	return MigrateOptions{ImportPresets: true, PlayTest: true}
}

// Axis is one verification dimension.
type Axis struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

// Result is the outcome of a migrate or revert run.
type Result struct {
	RunID    int64       `json:"run_id"`
	DeviceID string      `json:"device_id"`
	Method   Method      `json:"method"`
	Status   string      `json:"status"`
	BackupID int64       `json:"backup_id"`
	Backup   string      `json:"backup_path,omitempty"`
	Axes     []Axis      `json:"axes,omitempty"`
	Imported int         `json:"imported_presets"`
	Next     []string    `json:"next,omitempty"`
	Scan     *ScanResult `json:"scan,omitempty"`
	Log      string      `json:"log"`
	Error    string      `json:"error,omitempty"`
}

// USBSteps are shown when neither telnet nor SSH is reachable.
var USBSteps = []string{
	"Prepare a USB stick: touchhub-cli usb prepare <drive> (FAT32, MBR, boot flag, empty file remote_services).",
	"Plug the stick into the speaker's USB service port.",
	"Unplug the speaker's power, wait 10 seconds, plug it back in.",
	"Wait until the speaker is back on the network (about 1 to 2 minutes), then continue the migration.",
}

// Migrate runs the whole flow: scan, firmware check, backup, apply, reboot,
// verify. It is idempotent: an already migrated device is re-verified.
func (e *Engine) Migrate(ctx context.Context, ep devices.Endpoint, opts MigrateOptions) (*Result, error) {
	e.defaults()

	var log strings.Builder

	scan, err := e.Scan(ctx, ep)
	if err != nil {
		return nil, err
	}

	res := &Result{DeviceID: scan.Report.DeviceID, Scan: scan}
	e.recordDevice(ctx, ep, scan.Report)

	runID, err := e.Store.StartRun(ctx, res.DeviceID, "migrate")
	if err != nil {
		return nil, err
	}

	res.RunID = runID

	finish := func(status string, ferr error) (*Result, error) {
		res.Status = status
		if ferr != nil {
			res.Error = ferr.Error()
			fmt.Fprintf(&log, "ERROR: %v\n", ferr)
		}

		res.Log = log.String()

		raw, _ := json.Marshal(res)
		if err := e.Store.FinishRun(context.WithoutCancel(ctx), runID, string(res.Method), status, res.BackupID, res.Log, string(raw)); err != nil {
			e.Log.Error("record migration run", "err", err)
		}

		return res, nil
	}

	fmt.Fprintf(&log, "device %s %q (%s), firmware %s, cloud %s [%s]\n", scan.Report.DeviceID, scan.Report.Name, scan.Report.Type,
		scan.Report.Firmware, scan.Report.MargeURL, scan.State)

	if !scan.FirmwareOK && !opts.AllowOldFirmware {
		res.Next = []string{"Update the firmware to 27.0.6 first. TouchHub only offers an update after you explicitly approve it for this device."}
		return finish(StatusFirmwareTooOld, nil)
	}

	// Backup before any write.
	snap := &Snapshot{
		DeviceID: res.DeviceID, TakenAt: time.Now().UTC(), Report: scan.Report,
		URLs: scan.URLs, URLSource: scan.URLSource, Raw: fetchRaw(ctx, ep, e.HTTPTimeout),
	}

	method := opts.Method
	if method == MethodAuto {
		method = scan.Recommended
	}

	res.Method = method

	if method == MethodSSH {
		if s, err := openSSH(ep.Host, ep.SSHPort, &log); err == nil {
			snap.PrivateCfg, _ = s.readCfg()
			s.close()
		}
	}

	res.BackupID, res.Backup, err = saveBackup(ctx, e.Store, e.BackupDir, "pre-migration", snap)
	if err != nil {
		return finish(StatusFailed, fmt.Errorf("backup: %w", err))
	}

	fmt.Fprintf(&log, "backup #%d written to %s\n", res.BackupID, res.Backup)

	stations := e.importStations(ctx, scan.Report.Presets, &log)

	target := e.Target()

	switch {
	case scan.URLSource != "unknown" && scan.URLs == target:
		fmt.Fprintln(&log, "URLs already point at TouchHub, skipping write and reboot")
	case method == MethodUSB:
		res.Next = USBSteps
		return finish(StatusNeedsUSB, nil)
	default:
		if err := e.apply(ep, method, target, opts, &log); err != nil {
			return finish(StatusFailed, err)
		}

		if err := e.rebootAndWait(ctx, ep, method, &log); err != nil {
			return finish(StatusFailed, err)
		}
	}

	res.Axes, res.Imported = e.verify(ctx, ep, stations, opts, &log)

	if method == MethodSSH && scan.Report.SSH && !opts.PersistSSH {
		res.Next = append(res.Next, "If you used a USB stick, remove it now. SSH stays closed after the next reboot.")
	}

	for _, a := range res.Axes {
		if !a.OK {
			return finish(StatusVerifyIncomplete, nil)
		}
	}

	return finish(StatusSucceeded, nil)
}

func (e *Engine) recordDevice(ctx context.Context, ep devices.Endpoint, r *devices.Report) {
	err := e.Store.UpsertDevice(ctx, store.Device{
		DeviceID: r.DeviceID, Name: r.Name, Type: r.Type, Host: ep.Host, HTTPPort: ep.HTTPPort, Firmware: r.Firmware,
		MargeURL: r.MargeURL, MargeState: string(r.MargeState), Profile: r.Profile.Key, Telnet: r.Telnet, SSH: r.SSH, LastSeen: time.Now(),
	})
	if err != nil {
		e.Log.Warn("record device", "err", err)
	}
}

// apply writes the URLs with the chosen method.
func (e *Engine) apply(ep devices.Endpoint, method Method, u URLs, opts MigrateOptions, log *strings.Builder) error {
	switch method {
	case MethodTelnet:
		t, err := openTelnet(ep.Host, ep.TelnetPort, log)
		if err != nil {
			return fmt.Errorf("telnet: %w", err)
		}
		defer t.close()

		return t.applyURLs(u)

	case MethodSSH:
		s, err := openSSH(ep.Host, ep.SSHPort, log)
		if err != nil {
			return fmt.Errorf("ssh: %w", err)
		}
		defer s.close()

		cfg, err := s.readCfg()
		if err != nil {
			return err
		}

		updated, err := RewriteCfg(cfg, u)
		if err != nil {
			return err
		}

		if err := s.writeCfg(updated); err != nil {
			return err
		}

		if opts.PersistSSH {
			if err := s.setPersistentSSH(true); err != nil {
				return fmt.Errorf("persist ssh: %w", err)
			}
		}

		// If an envswitch layer exists it overrides the XML at boot. Keep
		// both layers in sync when telnet is reachable (best effort).
		if ep.PortOpen(ep.TelnetPort, e.ProbeTimeout) {
			if t, err := openTelnet(ep.Host, ep.TelnetPort, log); err == nil {
				if err := t.applyURLs(u); err != nil {
					fmt.Fprintf(log, "note: telnet re-sync failed (%v); the XML file is authoritative unless an envswitch layer exists\n", err)
				}

				t.close()
			}
		}

		return nil
	}

	return fmt.Errorf("method %q cannot write URLs", method)
}

func (e *Engine) rebootAndWait(ctx context.Context, ep devices.Endpoint, method Method, log *strings.Builder) error {
	switch method {
	case MethodTelnet:
		t, err := openTelnet(ep.Host, ep.TelnetPort, log)
		if err != nil {
			return fmt.Errorf("reboot via telnet: %w", err)
		}

		_ = t.reboot()
		t.close()
	case MethodSSH:
		s, err := openSSH(ep.Host, ep.SSHPort, log)
		if err != nil {
			return fmt.Errorf("reboot via ssh: %w", err)
		}

		s.reboot()
		s.close()
	}

	fmt.Fprintln(log, "waiting for the device to come back")

	return e.waitUp(ctx, ep)
}

func (e *Engine) waitUp(ctx context.Context, ep devices.Endpoint) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(e.RebootGrace):
	}

	deadline := time.Now().Add(e.RebootTimeout)
	c := ep.Client(e.HTTPTimeout)

	for {
		if _, err := c.GetDeviceInfo(); err == nil {
			return nil
		}

		if time.Now().After(deadline) {
			return fmt.Errorf("device did not come back within %s", e.RebootTimeout)
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(e.PollInterval):
		}
	}
}

// importStations stores every radio preset we can resolve as a station.
func (e *Engine) importStations(ctx context.Context, presets []devices.PresetSummary, log *strings.Builder) map[int]store.Station {
	out := map[int]store.Station{}

	for _, p := range presets {
		if p.Station == nil || p.Station.StreamURL == "" {
			continue
		}

		st, err := e.Store.UpsertStation(ctx, store.Station{
			Name: p.Station.Name, StreamURL: p.Station.StreamURL, ImageURL: p.Station.ImageURL, Source: "import:" + p.Station.Via,
		})
		if err != nil {
			fmt.Fprintf(log, "import preset %d: %v\n", p.Slot, err)
			continue
		}

		out[p.Slot] = st
		fmt.Fprintf(log, "imported preset %d %q (%s, via %s)\n", p.Slot, st.Name, st.StreamURL, p.Station.Via)
	}

	return out
}

// Verify checks a migrated device without changing anything except the
// account pairing when it is missing.
func (e *Engine) Verify(ctx context.Context, ep devices.Endpoint) []Axis {
	e.defaults()

	var log strings.Builder

	axes, _ := e.verify(ctx, ep, nil, MigrateOptions{}, &log)

	return axes
}

func (e *Engine) verify(ctx context.Context, ep devices.Endpoint, stations map[int]store.Station, opts MigrateOptions, log *strings.Builder) ([]Axis, int) {
	c := ep.Client(e.HTTPTimeout)

	var axes []Axis

	info, err := c.GetDeviceInfo()
	if err != nil {
		return []Axis{{Name: "urls", Detail: "device unreachable: " + err.Error()}}, 0
	}

	state := devices.ClassifyMarge(info.MargeURL, e.BaseURL)
	axes = append(axes, Axis{Name: "urls", OK: state == devices.MargeTouchHub, Detail: info.MargeURL})

	// Pairing: the device needs TouchHub's account ID. A leftover ID from
	// Bose or a community server is not enough: the speaker asks TouchHub
	// for that account, gets nothing, drops the ID and then lacks the cloud
	// sources such as LOCAL_INTERNET_RADIO (seen on the real ST300).
	own, aerr := e.accountID(ctx)
	if aerr != nil {
		return append(axes, Axis{Name: "pairing", Detail: aerr.Error()}), 0
	}

	pair := Axis{Name: "pairing", OK: info.MargeAccountUUID == own, Detail: info.MargeAccountUUID}
	if !pair.OK {
		if info.MargeAccountUUID != "" {
			fmt.Fprintf(log, "device has foreign account %s, pairing with %s\n", info.MargeAccountUUID, own)
		}

		id, perr := e.pair(ctx, ep, log)
		pair.OK, pair.Detail = perr == nil, id
		if perr != nil {
			pair.Detail = perr.Error()
		} else {
			fmt.Fprintf(log, "waiting %s for the speaker to sync the new account\n", e.PairSettle)
			sleepCtx(ctx, e.PairSettle)
		}
	}

	axes = append(axes, pair)

	imported := 0
	presetAxis := Axis{Name: "presets", OK: true}

	for slot := 1; slot <= 6; slot++ {
		st, ok := stations[slot]
		if !ok || !opts.ImportPresets {
			continue
		}

		if err := c.StorePreset(slot, media.StationContentItem(e.BaseURL, st)); err != nil {
			presetAxis.OK = false
			presetAxis.Detail += fmt.Sprintf("slot %d: %v; ", slot, err)

			continue
		}

		imported++
	}

	presets, err := c.GetPresets()

	// The radio check needs something in slot 1. Only an empty slot is
	// ever filled; an existing preset is never overwritten for a test.
	if err == nil && opts.PlayTest && !hasSlot(presets, 1) {
		if st, terr := e.testStation(ctx); terr == nil {
			if serr := c.StorePreset(1, media.StationContentItem(e.BaseURL, st)); serr == nil {
				fmt.Fprintf(log, "slot 1 was empty, stored test preset %q\n", st.Name)
				presets, err = c.GetPresets()
			} else {
				fmt.Fprintf(log, "could not store test preset: %v\n", serr)
			}
		}
	}

	if err != nil {
		presetAxis.OK, presetAxis.Detail = false, "read presets: "+err.Error()
	} else if presetAxis.OK {
		presetAxis.Detail = fmt.Sprintf("%d preset(s), %d re-pointed at TouchHub", len(presets.Preset), imported)
	}

	axes = append(axes, presetAxis)

	if opts.PlayTest {
		axes = append(axes, e.radioCheck(ctx, ep, presets, log))
	}

	zone := Axis{Name: "zone", OK: true, Detail: "zone API reachable"}
	if _, err := c.GetZone(); err != nil {
		zone.OK, zone.Detail = false, err.Error()
	}

	axes = append(axes, zone)

	for _, a := range axes {
		fmt.Fprintf(log, "verify %-8s %-5v %s\n", a.Name, a.OK, a.Detail)
	}

	return axes, imported
}

// radioCheck presses PRESET_1 and waits for radio playback, then returns
// the device to standby if it was in standby before.
func (e *Engine) radioCheck(ctx context.Context, ep devices.Endpoint, presets *models.Presets, log *strings.Builder) Axis {
	a := Axis{Name: "radio"}
	c := ep.Client(e.HTTPTimeout)

	if presets == nil || len(presets.Preset) == 0 || presets.Preset[0].ID != 1 || presets.Preset[0].ContentItem == nil {
		a.Detail = "preset 1 is empty, nothing to play"
		return a
	}

	before, _ := c.GetNowPlaying()
	wasStandby := before != nil && before.Source == "STANDBY"

	if err := c.SelectPreset(1); err != nil {
		a.Detail = "PRESET_1: " + err.Error()
		return a
	}

	deadline := time.Now().Add(e.PlayTimeout)

	for time.Now().Before(deadline) {
		np, err := c.GetNowPlaying()
		// Only PLAY_STATE proves audio arrives: a real ST20 reports
		// BUFFERING_STATE for a few seconds even when the stream works,
		// and would keep doing so for a dead stream.
		if err == nil && np.Source != "STANDBY" && np.PlayStatus == "PLAY_STATE" {
			a.OK = true
			a.Detail = fmt.Sprintf("%s %s %s", np.Source, np.StationName, np.PlayStatus)

			break
		}

		if err == nil {
			a.Detail = fmt.Sprintf("%s %s", np.Source, np.PlayStatus)
		}

		select {
		case <-ctx.Done():
			a.Detail = ctx.Err().Error()
			return a
		case <-time.After(time.Second):
		}
	}

	if wasStandby {
		if err := c.SendKey("POWER"); err != nil {
			fmt.Fprintf(log, "note: could not return to standby: %v\n", err)
		}
	}

	return a
}

// pair gives the device an account ID: HTTP /setMargeAccount first, telnet
// envswitch as fallback (same order as gesellix PairAccount).
func (e *Engine) pair(ctx context.Context, ep devices.Endpoint, log *strings.Builder) (string, error) {
	id, err := e.accountID(ctx)
	if err != nil {
		return "", err
	}

	body := "<PairDeviceWithAccount><accountId>" + id + "</accountId><userAuthToken>touchhub</userAuthToken></PairDeviceWithAccount>"

	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+ep.HTTPAddr()+"/setMargeAccount", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/xml")

	resp, err := (&http.Client{Timeout: 12 * time.Second}).Do(req)
	if err == nil {
		_ = resp.Body.Close()
		if resp.StatusCode/100 == 2 {
			fmt.Fprintf(log, "paired account %s via HTTP /setMargeAccount\n", id)
			return id, nil
		}

		fmt.Fprintf(log, "/setMargeAccount returned %d, trying telnet\n", resp.StatusCode)
	}

	t, terr := openTelnet(ep.Host, ep.TelnetPort, log)
	if terr != nil {
		return "", fmt.Errorf("pairing: HTTP failed and telnet unavailable: %w", terr)
	}
	defer t.close()

	if err := t.setAccount(id); err != nil {
		return "", err
	}

	return id, nil
}

// accountID returns this installation's marge account ID (7 digits,
// generated once).
func (e *Engine) accountID(ctx context.Context) (string, error) {
	if v, err := e.Store.GetSetting(ctx, "marge.account_id"); err == nil {
		return v, nil
	}

	n, err := rand.Int(rand.Reader, big.NewInt(9_000_000))
	if err != nil {
		return "", err
	}

	id := fmt.Sprintf("%07d", n.Int64()+1_000_000)

	return id, e.Store.SetSetting(ctx, "marge.account_id", id)
}

// RevertOptions selects the revert target.
type RevertOptions struct {
	Target         string `json:"target"`              // "bose" (factory URLs) or "backup"
	BackupID       int64  `json:"backup_id,omitempty"` // for Target "backup"; 0 = latest pre-migration backup
	RestorePresets bool   `json:"restore_presets"`     // also write back the presets from the backup
	Method         Method `json:"method,omitempty"`    // empty: automatic
}

// Revert points the device back at Bose or at the URLs of a backup.
func (e *Engine) Revert(ctx context.Context, ep devices.Endpoint, opts RevertOptions) (*Result, error) {
	e.defaults()

	var log strings.Builder

	scan, err := e.Scan(ctx, ep)
	if err != nil {
		return nil, err
	}

	res := &Result{DeviceID: scan.Report.DeviceID, Scan: scan}

	runID, err := e.Store.StartRun(ctx, res.DeviceID, "revert")
	if err != nil {
		return nil, err
	}

	res.RunID = runID

	finish := func(status string, ferr error) (*Result, error) {
		res.Status = status
		if ferr != nil {
			res.Error = ferr.Error()
			fmt.Fprintf(&log, "ERROR: %v\n", ferr)
		}

		res.Log = log.String()
		raw, _ := json.Marshal(res)
		_ = e.Store.FinishRun(context.WithoutCancel(ctx), runID, string(res.Method), status, res.BackupID, res.Log, string(raw))

		return res, nil
	}

	target := cloudemu.BoseURLs

	var snap *Snapshot

	if opts.Target == "backup" {
		id := opts.BackupID
		if id == 0 {
			id, err = e.latestBackup(ctx, res.DeviceID, "pre-migration")
			if err != nil {
				return finish(StatusFailed, err)
			}
		}

		snap, err = LoadSnapshot(ctx, e.Store, id)
		if err != nil {
			return finish(StatusFailed, err)
		}

		if snap.DeviceID != res.DeviceID {
			return finish(StatusFailed, fmt.Errorf("backup %d belongs to %s, not %s", id, snap.DeviceID, res.DeviceID))
		}

		if !Complete(snap.URLs) {
			return finish(StatusFailed, fmt.Errorf("backup %d has no complete URL set (source %s); revert to bose instead", id, snap.URLSource))
		}

		target = snap.URLs
		fmt.Fprintf(&log, "reverting to backup #%d from %s\n", id, snap.TakenAt.Format(time.RFC3339))
	}

	pre := &Snapshot{DeviceID: res.DeviceID, TakenAt: time.Now().UTC(), Report: scan.Report, URLs: scan.URLs, URLSource: scan.URLSource, Raw: fetchRaw(ctx, ep, e.HTTPTimeout)}

	res.BackupID, res.Backup, err = saveBackup(ctx, e.Store, e.BackupDir, "pre-revert", pre)
	if err != nil {
		return finish(StatusFailed, err)
	}

	method := opts.Method
	if method == MethodAuto {
		method = scan.Recommended
	}

	res.Method = method

	if method == MethodUSB {
		res.Next = USBSteps
		return finish(StatusNeedsUSB, nil)
	}

	if err := e.apply(ep, method, target, MigrateOptions{}, &log); err != nil {
		return finish(StatusFailed, err)
	}

	if err := e.rebootAndWait(ctx, ep, method, &log); err != nil {
		return finish(StatusFailed, err)
	}

	c := ep.Client(e.HTTPTimeout)

	info, err := c.GetDeviceInfo()
	if err != nil {
		return finish(StatusFailed, err)
	}

	res.Axes = append(res.Axes, Axis{Name: "urls", OK: info.MargeURL == target.Marge, Detail: info.MargeURL})

	if opts.RestorePresets && snap != nil {
		res.Axes = append(res.Axes, restorePresets(c, snap.Raw["presets"], &log))
	}

	for _, a := range res.Axes {
		if !a.OK {
			return finish(StatusVerifyIncomplete, nil)
		}
	}

	return finish(StatusSucceeded, nil)
}

func (e *Engine) latestBackup(ctx context.Context, deviceID, reason string) (int64, error) {
	list, err := e.Store.ListBackups(ctx, deviceID)
	if err != nil {
		return 0, err
	}

	for _, b := range list {
		if b.Reason == reason {
			return b.ID, nil
		}
	}

	return 0, fmt.Errorf("no %s backup for %s", reason, deviceID)
}

func restorePresets(c interface {
	StorePreset(int, *models.ContentItem) error
}, presetsXML string, log *strings.Builder,
) Axis {
	a := Axis{Name: "presets", OK: true}

	var p models.Presets
	if err := xmlUnmarshal(presetsXML, &p); err != nil {
		return Axis{Name: "presets", Detail: "backup has no readable presets: " + err.Error()}
	}

	n := 0

	for _, pr := range p.Preset {
		if pr.ContentItem == nil {
			continue
		}

		if err := c.StorePreset(pr.ID, pr.ContentItem); err != nil {
			a.OK = false
			a.Detail += fmt.Sprintf("slot %d: %v; ", pr.ID, err)

			continue
		}

		n++
	}

	if a.OK {
		a.Detail = fmt.Sprintf("restored %d preset(s)", n)
	}

	fmt.Fprintf(log, "restore presets: %s\n", a.Detail)

	return a
}

func hasSlot(p *models.Presets, slot int) bool {
	if p == nil {
		return false
	}

	for _, pr := range p.Preset {
		if pr.ID == slot && pr.ContentItem != nil {
			return true
		}
	}

	return false
}

// DefaultTestStream is used for the radio check when slot 1 is empty.
// Deutschlandfunk: public broadcaster, stable plain MP3, no HTTPS needed
// downstream because the speaker plays it through the stream proxy.
const DefaultTestStream = "https://st01.sslstream.dlf.de/dlf/01/128/mp3/stream.mp3"

// testStation returns the station used for the radio check. The stream can
// be changed with the setting "migration.test_stream".
func (e *Engine) testStation(ctx context.Context) (store.Station, error) {
	url, err := e.Store.GetSetting(ctx, "migration.test_stream")
	if err != nil {
		url = DefaultTestStream
	}

	return e.Store.UpsertStation(ctx, store.Station{Name: "TouchHub Test", StreamURL: url, Source: "test"})
}

func sleepCtx(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

// PresetRestoreResult lists what RestorePresets wrote.
type PresetRestoreResult struct {
	DeviceID string `json:"device_id"`
	BackupID int64  `json:"backup_id"`
	Axes     []Axis `json:"axes"` // one entry per slot of the backup
}

// RestorePresets writes the presets of a backup back to a migrated device,
// with radio stations re-pointed at TouchHub (never at the old cloud).
// Only empty slots are filled unless overwrite is set. backupID 0 means the
// latest pre-migration backup.
func (e *Engine) RestorePresets(ctx context.Context, ep devices.Endpoint, backupID int64, overwrite bool) (*PresetRestoreResult, error) {
	e.defaults()

	c := ep.Client(e.HTTPTimeout)

	info, err := c.GetDeviceInfo()
	if err != nil {
		return nil, fmt.Errorf("read /info: %w", err)
	}

	if backupID == 0 {
		if backupID, err = e.latestBackup(ctx, info.DeviceID, "pre-migration"); err != nil {
			return nil, err
		}
	}

	snap, err := LoadSnapshot(ctx, e.Store, backupID)
	if err != nil {
		return nil, err
	}

	if snap.DeviceID != info.DeviceID || snap.Report == nil {
		return nil, fmt.Errorf("backup %d belongs to %s, not to %s", backupID, snap.DeviceID, info.DeviceID)
	}

	current, err := c.GetPresets()
	if err != nil {
		return nil, err
	}

	var log strings.Builder

	stations := e.importStations(ctx, snap.Report.Presets, &log)
	res := &PresetRestoreResult{DeviceID: info.DeviceID, BackupID: backupID}

	for _, p := range snap.Report.Presets {
		a := Axis{Name: fmt.Sprintf("preset %d", p.Slot), Detail: p.Name}

		switch {
		case hasSlot(current, p.Slot) && !overwrite:
			a.OK, a.Detail = true, p.Name+": slot not empty, kept"
		default:
			item := &models.ContentItem{Source: p.Source, Type: p.Type, Location: p.Location, ItemName: p.Name, IsPresetable: true}
			if st, ok := stations[p.Slot]; ok {
				item = media.StationContentItem(e.BaseURL, st)
			}

			if err := c.StorePreset(p.Slot, item); err != nil {
				a.Detail = p.Name + ": " + err.Error()
			} else {
				a.OK = true
			}
		}

		res.Axes = append(res.Axes, a)
	}

	return res, nil
}
