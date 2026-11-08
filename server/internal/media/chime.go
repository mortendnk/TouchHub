package media

import (
	"bytes"
	"encoding/binary"
	"math"
	"net/http"
	"sync"
)

// ChimePath is where speakers fetch the built-in announcement gong. It needs
// no API key: speakers cannot send one.
const ChimePath = "/media/chime.wav"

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
