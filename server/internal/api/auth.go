package api

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/mortendnk/touchhub/server/internal/store"
)

// Setting keys.
const (
	SettingAPIKey        = "api.key"              // admin key, plain (shown by `touchhub-cli apikey`)
	settingPasswordHash  = "admin.password_hash"  // bcrypt
	settingSessionSecret = "admin.session_secret" // HMAC key for session cookies
)

const (
	sessionCookie = "th_session"
	sessionTTL    = 30 * 24 * time.Hour
	minPassword   = 8
)

// EnsureAPIKey returns the admin API key, creating it on first use.
func EnsureAPIKey(ctx context.Context, st *store.Store) (string, error) {
	if k, err := st.GetSetting(ctx, SettingAPIKey); err == nil && k != "" {
		return k, nil
	}

	k, err := newKey()
	if err != nil {
		return "", err
	}

	return k, st.SetSetting(ctx, SettingAPIKey, k)
}

// RotateAPIKey replaces the admin key and returns the new one.
func RotateAPIKey(ctx context.Context, st *store.Store) (string, error) {
	k, err := newKey()
	if err != nil {
		return "", err
	}

	return k, st.SetSetting(ctx, SettingAPIKey, k)
}

func newKey() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}

	return "th_" + hex.EncodeToString(b), nil
}

type authKind int

const (
	authNone authKind = iota
	authKey
	authSession
)

// authenticate checks the API key headers and the session cookie.
func (s *Server) authenticate(r *http.Request) (authKind, error) {
	got := r.Header.Get("X-API-Key")
	if got == "" {
		if v, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
			got = strings.TrimSpace(v)
		}
	}

	if got != "" {
		admin, err := EnsureAPIKey(r.Context(), s.Store)
		if err != nil {
			return authNone, err
		}

		if subtle.ConstantTimeCompare([]byte(got), []byte(admin)) == 1 {
			return authKey, nil
		}

		if ok, err := s.Store.LookupAPIKey(r.Context(), got); err != nil || ok {
			return authKey, err
		}

		return authNone, nil
	}

	if c, err := r.Cookie(sessionCookie); err == nil && s.validSession(r.Context(), c.Value) {
		return authSession, nil
	}

	return authNone, nil
}

func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		kind, err := s.authenticate(r)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}

		rl := roleAdmin

		// A wrong key is an error, not a reason to fall back to household.
		presented := r.Header.Get("X-API-Key") != "" || strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ")

		if kind == authNone {
			if presented || !s.householdAllowed(r) {
				writeError(w, http.StatusUnauthorized, errors.New("missing or wrong API key or session"))
				return
			}

			rl = roleHousehold
		}

		// Cookie sessions: reject cross-site writes (SameSite=Strict already
		// blocks most; this also covers old browsers).
		if kind == authSession && r.Method != http.MethodGet && r.Method != http.MethodHead && !sameOrigin(r) {
			writeError(w, http.StatusForbidden, errors.New("cross-origin request rejected"))
			return
		}

		if rl == roleHousehold && r.Method != http.MethodGet && r.Method != http.MethodHead && !sameOrigin(r) {
			writeError(w, http.StatusForbidden, errors.New("cross-origin request rejected"))
			return
		}

		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, rl)))
	})
}

func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true // not a browser cross-site request (or same-origin fetch in old browsers)
	}

	u, err := url.Parse(origin)

	return err == nil && strings.EqualFold(u.Host, r.Host)
}

func (s *Server) sessionSecret(ctx context.Context) ([]byte, error) {
	if v, err := s.Store.GetSetting(ctx, settingSessionSecret); err == nil && v != "" {
		return hex.DecodeString(v)
	}

	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}

	return b, s.Store.SetSetting(ctx, settingSessionSecret, hex.EncodeToString(b))
}

// newSession returns "<expiry unix>.<hmac>".
func (s *Server) newSession(ctx context.Context) (string, time.Time, error) {
	secret, err := s.sessionSecret(ctx)
	if err != nil {
		return "", time.Time{}, err
	}

	exp := time.Now().Add(sessionTTL)
	payload := strconv.FormatInt(exp.Unix(), 10)

	return payload + "." + sign(secret, payload), exp, nil
}

func (s *Server) validSession(ctx context.Context, v string) bool {
	payload, sig, ok := strings.Cut(v, ".")
	if !ok {
		return false
	}

	exp, err := strconv.ParseInt(payload, 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return false
	}

	secret, err := s.sessionSecret(ctx)
	if err != nil {
		return false
	}

	return hmac.Equal([]byte(sig), []byte(sign(secret, payload)))
}

func sign(secret []byte, payload string) string {
	m := hmac.New(sha256.New, secret)
	m.Write([]byte(payload))

	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (s *Server) passwordSet(ctx context.Context) bool {
	v, err := s.Store.GetSetting(ctx, settingPasswordHash)
	return err == nil && v != ""
}

// AuthStatus tells the web UI what to show.
type AuthStatus struct {
	SetupRequired bool   `json:"setup_required"` // no admin password yet
	Authenticated bool   `json:"authenticated"`  // may use the app (admin or household)
	Role          string `json:"role"`           // admin, household or empty
	Version       string `json:"version"`
}

func (s *Server) authStatus(w http.ResponseWriter, r *http.Request) {
	kind, _ := s.authenticate(r)

	rl := roleNone

	switch {
	case kind != authNone:
		rl = roleAdmin
	case s.householdAllowed(r):
		rl = roleHousehold
	}

	writeJSON(w, http.StatusOK, AuthStatus{
		SetupRequired: !s.passwordSet(r.Context()), Authenticated: rl != roleNone, Role: rl.String(), Version: s.Version,
	})
}

// SetupRequest sets the first admin password. The admin API key proves
// that the caller has access to the server (it is printed by the LXC
// installer and by `touchhub-cli apikey`), so nobody else on the LAN can
// claim a fresh installation.
type SetupRequest struct {
	APIKey   string `json:"api_key"`
	Password string `json:"password"`
}

func (s *Server) authSetup(w http.ResponseWriter, r *http.Request) {
	var req SetupRequest
	if !decodeBody(w, r, &req) {
		return
	}

	if s.passwordSet(r.Context()) {
		writeError(w, http.StatusConflict, errors.New("admin password is already set"))
		return
	}

	admin, err := EnsureAPIKey(r.Context(), s.Store)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(req.APIKey)), []byte(admin)) != 1 {
		writeError(w, http.StatusUnauthorized, errors.New("wrong API key"))
		return
	}

	if err := s.setPassword(r.Context(), req.Password); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	s.startSession(w, r)
}

func (s *Server) setPassword(ctx context.Context, pw string) error {
	return SetAdminPassword(ctx, s.Store, pw)
}

// SetAdminPassword sets the web UI password (used by the installer through
// `touchhub-cli password`). Existing sessions stay valid.
func SetAdminPassword(ctx context.Context, st *store.Store, pw string) error {
	if len(pw) < minPassword {
		return errors.New("password must have at least 8 characters")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	return st.SetSetting(ctx, settingPasswordHash, string(hash))
}

// AdminPasswordSet reports whether a web UI password exists.
func AdminPasswordSet(ctx context.Context, st *store.Store) bool {
	v, err := st.GetSetting(ctx, settingPasswordHash)
	return err == nil && v != ""
}

// RandomPassword returns a readable random password (for the installer).
func RandomPassword() (string, error) {
	const alphabet = "abcdefghjkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"

	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}

	out := make([]byte, len(b))
	for i, c := range b {
		out[i] = alphabet[int(c)%len(alphabet)]
	}

	return string(out[:4]) + "-" + string(out[4:8]) + "-" + string(out[8:12]) + "-" + string(out[12:]), nil
}

func (s *Server) checkPassword(ctx context.Context, pw string) bool {
	hash, err := s.Store.GetSetting(ctx, settingPasswordHash)
	if err != nil || hash == "" {
		return false
	}

	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}

func (s *Server) authLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
	}
	if !decodeBody(w, r, &req) {
		return
	}

	if !s.checkPassword(r.Context(), req.Password) {
		time.Sleep(500 * time.Millisecond) // slow down guessing
		writeError(w, http.StatusUnauthorized, errors.New("wrong password"))

		return
	}

	s.startSession(w, r)
}

func (s *Server) startSession(w http.ResponseWriter, r *http.Request) {
	v, exp, err := s.newSession(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: v, Path: "/", Expires: exp, HttpOnly: true, SameSite: http.SameSiteStrictMode,
		Secure: r.TLS != nil,
	})
	writeJSON(w, http.StatusOK, AuthStatus{Authenticated: true, Version: s.Version})
}

func (s *Server) authLogout(w http.ResponseWriter, _ *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	ok(w)
}

func (s *Server) authChangePassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if !decodeBody(w, r, &req) {
		return
	}

	if !s.checkPassword(r.Context(), req.Current) {
		writeError(w, http.StatusUnauthorized, errors.New("wrong current password"))
		return
	}

	if err := s.setPassword(r.Context(), req.New); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	// A new secret ends every other session; this one gets a fresh cookie.
	if err := s.Store.SetSetting(r.Context(), settingSessionSecret, ""); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	s.startSession(w, r)
}

// --- API keys ---

func (s *Server) rotateAdminKey(w http.ResponseWriter, r *http.Request) {
	k, err := RotateAPIKey(r.Context(), s.Store)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"key": k})
}

func (s *Server) listAPIKeys(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListAPIKeys(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}

	writeJSON(w, http.StatusOK, list)
}

// NewAPIKey is returned once when a client key is created.
type NewAPIKey struct {
	store.APIKey
	Key string `json:"key"`
}

func (s *Server) createAPIKey(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if !decodeBody(w, r, &req) {
		return
	}

	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		writeError(w, http.StatusBadRequest, errors.New("name required"))
		return
	}

	k, err := newKey()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	meta, err := s.Store.AddAPIKey(r.Context(), req.Name, k)
	if err != nil {
		writeErr(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, NewAPIKey{APIKey: meta, Key: k})
}

func (s *Server) deleteAPIKey(w http.ResponseWriter, r *http.Request) {
	id, err := intParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	if err := s.Store.DeleteAPIKey(r.Context(), id); err != nil {
		writeErr(w, err)
		return
	}

	ok(w)
}
