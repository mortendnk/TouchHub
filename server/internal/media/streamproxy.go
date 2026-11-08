package media

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/mortendnk/touchhub/server/internal/store"
)

// StreamProxy serves /stream/{id}. Speakers only speak plain HTTP and
// struggle with HTTPS, redirects to HTTPS, playlists and HLS, so every
// station goes through here:
//   - plain ICY/MP3/AAC streams are passed through byte for byte, including
//     icy-* headers and in-band metadata if the speaker asked for it
//   - .m3u/.pls playlists are resolved to their first entry
//   - HLS (.m3u8) and anything the Go client cannot read (for example
//     "ICY 200 OK" status lines) is transcoded to MP3 by ffmpeg
type StreamProxy struct {
	Store  *store.Store
	FFmpeg string // path to ffmpeg, default "ffmpeg"
	Log    *slog.Logger
	Client *http.Client
	// Titles collects ICY StreamTitles of the streams being proxied.
	Titles *TitleBoard
}

// Mount registers the route.
func (p *StreamProxy) Mount(r chi.Router) {
	r.Get("/stream/{id}", p.serve)
	r.Head("/stream/{id}", p.serve)
}

func (p *StreamProxy) client() *http.Client {
	if p.Client != nil {
		return p.Client
	}

	// No overall timeout: streams are endless. Connect and header phases
	// are bounded by the transport.
	return &http.Client{Transport: &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		ResponseHeaderTimeout: 15 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		IdleConnTimeout:       30 * time.Second,
	}}
}

func (p *StreamProxy) logger() *slog.Logger {
	if p.Log == nil {
		return slog.Default()
	}

	return p.Log
}

func (p *StreamProxy) serve(w http.ResponseWriter, r *http.Request) {
	st, err := p.Store.GetStation(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}

	log := p.logger().With("station", st.ID, "name", st.Name, "remote", r.RemoteAddr)

	target := st.StreamURL
	if isPlaylist(target) {
		if resolved, err := p.resolvePlaylist(r.Context(), target); err == nil {
			target = resolved
		} else {
			log.Warn("playlist resolve failed", "err", err)
		}
	}

	if st.HLS || looksLikeHLS(target) {
		p.transcode(w, r, target, log)
		return
	}

	if err := p.passthrough(w, r, target, log); err != nil {
		log.Info("passthrough failed, falling back to ffmpeg", "err", err)
		p.transcode(w, r, target, log)
	}
}

var errUpstream = errors.New("upstream not usable")

func (p *StreamProxy) passthrough(w http.ResponseWriter, r *http.Request, target string, log *slog.Logger) error {
	req, err := http.NewRequestWithContext(r.Context(), r.Method, target, nil)
	if err != nil {
		return err
	}

	req.Header.Set("User-Agent", "TouchHub/1.0")

	// Always ask for in-band metadata so TouchHub knows the current title;
	// it is stripped again if the speaker did not ask for it.
	speakerWantsMeta := r.Header.Get("Icy-MetaData") == "1"
	if p.Titles != nil || speakerWantsMeta {
		req.Header.Set("Icy-MetaData", "1")
	}

	resp, err := p.client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if resp.StatusCode != http.StatusOK || strings.Contains(ct, "mpegurl") || strings.HasPrefix(ct, "text/html") {
		return fmt.Errorf("%w: status %d, content-type %q", errUpstream, resp.StatusCode, ct)
	}

	metaint, _ := strconv.Atoi(resp.Header.Get("Icy-Metaint"))

	for k, vs := range resp.Header {
		lk := strings.ToLower(k)
		if lk == "icy-metaint" && !speakerWantsMeta {
			continue
		}

		if strings.HasPrefix(lk, "icy-") || lk == "content-type" {
			for _, v := range vs {
				w.Header().Add(k, v)
			}
		}
	}

	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)

	if r.Method == http.MethodHead {
		return nil
	}

	log.Info("stream start", "mode", "passthrough", "content_type", ct, "metaint", metaint)

	var body io.Reader = resp.Body
	if metaint > 0 {
		stationID := chi.URLParam(r, "id")
		body = newICYReader(resp.Body, metaint, speakerWantsMeta, func(t string, ok bool) {
			if p.Titles != nil {
				p.Titles.observe(stationID, t, ok)
			}
		})
	}

	n, err := copyFlush(w, body)
	log.Info("stream end", "bytes", n, "err", err)

	return nil
}

func copyFlush(w http.ResponseWriter, r io.Reader) (int64, error) {
	f, _ := w.(http.Flusher)
	buf := make([]byte, 16<<10)

	var total int64

	for {
		n, err := r.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				return total, werr
			}

			total += int64(n)

			if f != nil {
				f.Flush()
			}
		}

		if err != nil {
			if errors.Is(err, io.EOF) {
				return total, nil
			}

			return total, err
		}
	}
}

func (p *StreamProxy) transcode(w http.ResponseWriter, r *http.Request, target string, log *slog.Logger) {
	w.Header().Set("Content-Type", "audio/mpeg")
	w.Header().Set("Cache-Control", "no-cache")

	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}

	bin := p.FFmpeg
	if bin == "" {
		bin = "ffmpeg"
	}

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	cmd := exec.CommandContext(ctx, bin, "-hide_banner", "-loglevel", "error", "-reconnect", "1", "-reconnect_streamed", "1",
		"-reconnect_delay_max", "5", "-i", target, "-vn", "-c:a", "libmp3lame", "-b:a", "128k", "-ar", "44100", "-f", "mp3", "pipe:1")

	out, err := cmd.StdoutPipe()
	if err != nil {
		http.Error(w, "transcoder unavailable", http.StatusBadGateway)
		return
	}

	if err := cmd.Start(); err != nil {
		log.Error("ffmpeg start", "err", err)
		http.Error(w, "transcoder unavailable", http.StatusBadGateway)

		return
	}

	log.Info("stream start", "mode", "ffmpeg")
	w.WriteHeader(http.StatusOK)

	n, err := copyFlush(w, out)
	cancel()

	_ = cmd.Wait()

	log.Info("stream end", "bytes", n, "err", err)
}

func isPlaylist(u string) bool {
	l := strings.ToLower(u)
	if i := strings.IndexByte(l, '?'); i >= 0 {
		l = l[:i]
	}

	return strings.HasSuffix(l, ".m3u") || strings.HasSuffix(l, ".pls")
}

func looksLikeHLS(u string) bool {
	l := strings.ToLower(u)
	if i := strings.IndexByte(l, '?'); i >= 0 {
		l = l[:i]
	}

	return strings.HasSuffix(l, ".m3u8")
}

// resolvePlaylist returns the first stream URL of an .m3u or .pls file.
func (p *StreamProxy) resolvePlaylist(ctx context.Context, u string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}

	resp, err := p.client().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	return firstPlaylistEntry(io.LimitReader(resp.Body, 64<<10))
}

func firstPlaylistEntry(r io.Reader) (string, error) {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "[") {
			continue
		}

		if i := strings.IndexByte(line, '='); i >= 0 && strings.HasPrefix(strings.ToLower(line), "file") {
			line = strings.TrimSpace(line[i+1:])
		}

		if strings.HasPrefix(line, "http://") || strings.HasPrefix(line, "https://") {
			return line, nil
		}
	}

	return "", errors.New("no stream URL in playlist")
}
