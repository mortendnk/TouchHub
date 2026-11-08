package migrate

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mortendnk/touchhub/server/internal/devices"
	"github.com/mortendnk/touchhub/server/internal/store"
)

// backupEndpoints are read verbatim into every snapshot.
var backupEndpoints = []string{
	"info", "presets", "sources", "name", "getZone", "volume", "bass", "bassCapabilities",
	"capabilities", "recents", "networkInfo", "now_playing", "supportedURLs",
	"audiodspcontrols", "audioproducttonecontrols", "audioproductlevelcontrols",
	"productcechdmicontrol", "producthdmiassignmentcontrols",
}

// Snapshot is everything readable from a device at one point in time.
type Snapshot struct {
	DeviceID   string            `json:"device_id"`
	TakenAt    time.Time         `json:"taken_at"`
	Report     *devices.Report   `json:"report"`
	URLs       URLs              `json:"urls"`
	URLSource  string            `json:"url_source"` // telnet | ssh | info | unknown
	Raw        map[string]string `json:"raw"`        // endpoint -> XML
	PrivateCfg string            `json:"private_cfg,omitempty"`
}

func fetchRaw(ctx context.Context, ep devices.Endpoint, timeout time.Duration) map[string]string {
	client := &http.Client{Timeout: timeout}
	out := map[string]string{}

	for _, name := range backupEndpoints {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+ep.HTTPAddr()+"/"+name, nil)
		if err != nil {
			continue
		}

		resp, err := client.Do(req)
		if err != nil {
			continue
		}

		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		_ = resp.Body.Close()

		if resp.StatusCode == http.StatusOK {
			out[name] = string(body)
		}
	}

	return out
}

// saveBackup writes the snapshot to SQLite and to
// <dir>/<deviceID>/<timestamp>/ (snapshot.json plus one XML per endpoint).
func saveBackup(ctx context.Context, st *store.Store, dir, reason string, snap *Snapshot) (int64, string, error) {
	raw, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return 0, "", err
	}

	path := filepath.Join(dir, snap.DeviceID, snap.TakenAt.UTC().Format("20060102T150405Z"))
	if err := os.MkdirAll(path, 0o750); err != nil {
		return 0, "", fmt.Errorf("backup dir: %w", err)
	}

	if err := os.WriteFile(filepath.Join(path, "snapshot.json"), raw, 0o600); err != nil {
		return 0, "", err
	}

	for name, body := range snap.Raw {
		if err := os.WriteFile(filepath.Join(path, name+".xml"), []byte(body), 0o600); err != nil {
			return 0, "", err
		}
	}

	if snap.PrivateCfg != "" {
		if err := os.WriteFile(filepath.Join(path, "SoundTouchSdkPrivateCfg.xml"), []byte(snap.PrivateCfg), 0o600); err != nil {
			return 0, "", err
		}
	}

	id, err := st.AddBackup(ctx, store.Backup{DeviceID: snap.DeviceID, Reason: reason, Path: path, Snapshot: string(raw)})
	if err != nil {
		return 0, "", err
	}

	return id, path, nil
}

// LoadSnapshot reads a stored backup.
func LoadSnapshot(ctx context.Context, st *store.Store, id int64) (*Snapshot, error) {
	b, err := st.GetBackup(ctx, id)
	if err != nil {
		return nil, err
	}

	var s Snapshot
	if err := json.Unmarshal([]byte(b.Snapshot), &s); err != nil {
		return nil, fmt.Errorf("decode backup %d: %w", id, err)
	}

	return &s, nil
}

func xmlUnmarshal(s string, v any) error {
	if strings.TrimSpace(s) == "" {
		return errors.New("empty document")
	}

	return xml.Unmarshal([]byte(s), v)
}

// BackupNow stores a snapshot of the device (presets, sources, settings) with
// the given reason, e.g. before a factory reset.
func (e *Engine) BackupNow(ctx context.Context, ep devices.Endpoint, deviceID, reason string) (int64, error) {
	snap := &Snapshot{DeviceID: deviceID, TakenAt: time.Now().UTC(), URLSource: "info", Raw: fetchRaw(ctx, ep, e.HTTPTimeout)}

	id, _, err := saveBackup(ctx, e.Store, e.BackupDir, reason, snap)

	return id, err
}
