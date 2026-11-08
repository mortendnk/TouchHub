package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"math"
	"net/http"
	"os/exec"
	"sync"
	"time"
)

// ChimePath is where speakers fetch the built-in announcement gong. It needs
// no API key: speakers cannot send one. ChimeMP3Path is the same gong as
// MP3 (made with ffmpeg once), which every speaker decodes.
const (
	ChimePath    = "/media/chime.wav"
	ChimeMP3Path = "/media/chime.mp3"
)

var (
	mp3Once sync.Once
	mp3Data []byte
)

// ChimeMP3 converts the gong with ffmpeg; nil when ffmpeg is missing.
func ChimeMP3(ffmpeg string) []byte {
	mp3Once.Do(func() {
		if ffmpeg == "" {
			ffmpeg = "ffmpeg"
		}

		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()

		cmd := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-loglevel", "error", "-f", "wav", "-i", "pipe:0", //nolint:gosec // configured binary
			"-codec:a", "libmp3lame", "-b:a", "128k", "-f", "mp3", "pipe:1")
		cmd.Stdin = bytes.NewReader(Chime())

		if out, err := cmd.Output(); err == nil && len(out) > 1000 {
			mp3Data = out
		}
	})

	return mp3Data
}

// ServeChimeMP3 answers GET /media/chime.mp3 (404 without ffmpeg).
func ServeChimeMP3(ffmpeg string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data := ChimeMP3(ffmpeg)
		if data == nil {
			http.NotFound(w, r)
			return
		}

		w.Header().Set("Content-Type", "audio/mpeg")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_, _ = w.Write(data)
	}
}

var (
	chimeOnce sync.Once
	chimeWAV  []byte
)

// Chime returns a two-tone gong as 16-bit mono PCM WAV, generated in code so
// no third-party audio is shipped.
func Chime() []byte {
	chimeOnce.Do(func() { chimeWAV = synthChime() })
	return chimeWAV
}

func synthChime() []byte {
	const rate = 22050

	notes := []struct {
		freq, start, length float64
	}{
		{659.25, 0, 1.1},    // E5
		{523.25, 0.45, 1.4}, // C5
	}

	total := int(rate * 1.9)
	pcm := make([]float64, total)

	for _, n := range notes {
		from := int(n.start * rate)
		for i := 0; i < int(n.length*rate) && from+i < total; i++ {
			t := float64(i) / rate
			env := math.Exp(-3.2*t) * math.Min(1, t*200) // soft attack, bell decay
			v := math.Sin(2*math.Pi*n.freq*t) + 0.35*math.Sin(2*math.Pi*n.freq*2*t) + 0.12*math.Sin(2*math.Pi*n.freq*3*t)
			pcm[from+i] += 0.32 * env * v
		}
	}

	var data bytes.Buffer
	for _, v := range pcm {
		_ = binary.Write(&data, binary.LittleEndian, int16(math.Max(-1, math.Min(1, v))*32767))
	}

	var b bytes.Buffer

	w := func(v any) { _ = binary.Write(&b, binary.LittleEndian, v) }

	b.WriteString("RIFF")
	w(uint32(36 + data.Len()))
	b.WriteString("WAVEfmt ")
	w(uint32(16))
	w(uint16(1)) // PCM
	w(uint16(1)) // mono
	w(uint32(rate))
	w(uint32(rate * 2))
	w(uint16(2))
	w(uint16(16))
	b.WriteString("data")
	w(uint32(data.Len()))
	b.Write(data.Bytes())

	return b.Bytes()
}

// ServeChime answers GET /media/chime.wav.
func ServeChime(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "audio/wav")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(Chime())
}
