package cloudemu

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/go-chi/chi/v5"

	"github.com/mortendnk/touchhub/server/internal/store"
)

// productIDs maps the <type> a device reports to the DEVICE IDs used in the
// Bose update index (captured from downloads.bose.com, see gesellix
// pkg/service/handlers/static/swupdate.xml). A product has one ID per module
// generation; a device only looks at its own.
var productIDs = map[string][]string{
	"SoundTouch 10":                    {"0x0939"},
	"SoundTouch 20":                    {"0x0923", "0x093B"},
	"SoundTouch 30":                    {"0x0924", "0x093C"},
	"SoundTouch 300":                   {"0x0949"},
	"SoundTouch Portable":              {"0x0925"},
	"Wave SoundTouch":                  {"0x0932", "0x093D"},
	"SoundTouch SA-4":                  {"0x0936", "0x0941"},
	"SoundTouch SA-5":                  {"0x093A"},
	"SoundTouch Wireless Link adapter": {"0x094A"},
}

// emptyIndex offers nothing, so no device ever starts an update on its own.
const emptyIndex = `<?xml version="1.0" encoding="UTF-8"?>
<INDEX REVISION="02.11.00">
</INDEX>
`

// swUpdate serves the update index. By default it is empty. A device that
// has an approved opt-in (table firmware_optin, set only through an explicit
// confirmation in the UI or CLI) gets an index that lists exactly the
// approved local .stu file, served from FirmwareDir.
type swUpdate struct {
	store       *store.Store
	firmwareDir string
	publicURL   string

	mu     sync.Mutex
	tokens map[string]string // download token -> absolute file path
}

// Approval is a pending firmware delivery for one device.
type Approval struct {
	DeviceID string
	Type     string // device <type>, picks the product IDs
	Version  string // RELEASE REVISION to announce, e.g. 27.0.6.46330.5043500
	File     string // file name inside FirmwareDir
}

func (s *swUpdate) handleIndex(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/xml")

	idx, err := s.indexFor(r.Context(), clientIP(r))
	if err != nil {
		_, _ = io.WriteString(w, emptyIndex)
		return
	}

	_, _ = io.WriteString(w, idx)
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}

	return host
}

var errNoOptIn = errors.New("no approved update for this client")

// indexFor builds the index for the device at ip, or errNoOptIn.
func (s *swUpdate) indexFor(ctx context.Context, ip string) (string, error) {
	if s.store == nil {
		return "", errNoOptIn
	}

	var (
		deviceID, devType, file string
	)

	err := s.store.DB.QueryRowContext(ctx, `SELECT d.device_id, d.type, f.file FROM firmware_optin f
		JOIN devices d ON d.device_id = f.device_id WHERE d.host = ?`, ip).Scan(&deviceID, &devType, &file)
	if err != nil {
		return "", errNoOptIn
	}

	ids := productIDs[devType]
	if len(ids) == 0 {
		return "", errNoOptIn
	}

	path, err := s.safePath(file)
	if err != nil {
		return "", err
	}

	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := crc32.NewIEEE()

	n, err := io.Copy(h, f)
	if err != nil {
		return "", err
	}

	token := s.newToken(path)
	version := versionFromFileName(file)

	var b strings.Builder

	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n" + `<INDEX REVISION="02.11.00">` + "\n")

	for _, id := range ids {
		fmt.Fprintf(&b, `  <DEVICE ID="%s" PRODUCTNAME="%s">
    <HARDWARE REVISION="00.01.00">
      <RELEASE REVISION="%s" HTTPHOST="%s" URLPATH="updates/files/%s" USBPATH="/updates/files/%s/Update.stu">
        <IMAGE SUBID="0" LENGTH="%d" CRC="0x%08x" FILENAME="%s"/>
      </RELEASE>
    </HARDWARE>
  </DEVICE>
`, id, devType, version, s.publicURL, token, token, n, h.Sum32(), filepath.Base(path))
	}

	b.WriteString("</INDEX>\n")

	if _, err := s.store.DB.ExecContext(ctx, "UPDATE firmware_optin SET served_at = CURRENT_TIMESTAMP WHERE device_id = ?", deviceID); err != nil {
		return "", err
	}

	return b.String(), nil
}

// versionFromFileName extracts "27.0.6.46330.5043500" from
// "Update_ti_27.0.6.46330.5043500.scm.stu" or the underscore variant.
func versionFromFileName(name string) string {
	base := strings.TrimSuffix(filepath.Base(name), ".stu")
	base = strings.TrimPrefix(base, "Update_ti_")

	var parts []string

	for _, p := range strings.FieldsFunc(base, func(r rune) bool { return r == '.' || r == '_' }) {
		if p == "" || strings.Trim(p, "0123456789") != "" {
			break
		}

		parts = append(parts, strings.TrimLeft(p, "0"))
	}

	for i, p := range parts {
		if p == "" {
			parts[i] = "0"
		}
	}

	return strings.Join(parts, ".")
}

func (s *swUpdate) safePath(file string) (string, error) {
	if s.firmwareDir == "" || file == "" || strings.ContainsAny(file, `/\`) || strings.HasPrefix(file, ".") {
		return "", fmt.Errorf("invalid firmware file %q", file)
	}

	return filepath.Join(s.firmwareDir, file), nil
}

func (s *swUpdate) newToken(path string) string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	tok := hex.EncodeToString(b)

	s.mu.Lock()
	if s.tokens == nil {
		s.tokens = map[string]string{}
	}

	s.tokens[tok] = path
	s.mu.Unlock()

	return tok
}

func (s *swUpdate) handleFile(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	path, ok := s.tokens[chi.URLParam(r, "token")]
	s.mu.Unlock()

	if !ok {
		http.NotFound(w, r)
		return
	}

	http.ServeFile(w, r, path)
}

// ApproveFirmware records an explicit, per-device approval. It is the only
// way a device can ever be offered an update.
func ApproveFirmware(ctx context.Context, st *store.Store, firmwareDir, deviceID, file, approvedBy string) error {
	sw := &swUpdate{firmwareDir: firmwareDir}

	path, err := sw.safePath(file)
	if err != nil {
		return err
	}

	if _, err := os.Stat(path); err != nil {
		return fmt.Errorf("firmware file: %w", err)
	}

	_, err = st.DB.ExecContext(ctx, `INSERT INTO firmware_optin(device_id, file, approved_by) VALUES(?,?,?)
		ON CONFLICT(device_id) DO UPDATE SET file=excluded.file, approved_by=excluded.approved_by, approved_at=CURRENT_TIMESTAMP, served_at=NULL`,
		deviceID, file, approvedBy)

	return err
}

// RevokeFirmware removes an approval.
func RevokeFirmware(ctx context.Context, st *store.Store, deviceID string) error {
	_, err := st.DB.ExecContext(ctx, "DELETE FROM firmware_optin WHERE device_id = ?", deviceID)
	return err
}
