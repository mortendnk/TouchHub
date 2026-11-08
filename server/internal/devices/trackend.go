package devices

import "github.com/gesellix/bose-soundtouch/pkg/models"

// EndWatch decides when a track played over UPnP is over. Real speakers do
// not always say so: the ST300 stays in PLAY_STATE with the position frozen
// at the end of a short clip (2026-11-08). A track counts as ended when the
// speaker reports STOP_STATE, or when the position has not moved for Stalls
// polls while it is at the end (or the length is unknown).
type EndWatch struct {
	Stalls int // polls without progress, default 3

	last int
	same int
}

// Ended feeds one now playing reading.
func (w *EndWatch) Ended(np *models.NowPlaying) bool {
	if np == nil {
		return false
	}

	switch np.PlayStatus {
	case "STOP_STATE":
		return true
	case "PAUSE_STATE", "BUFFERING_STATE":
		w.same = 0
		return false
	}

	if np.Time == nil {
		return false
	}

	stalls := w.Stalls
	if stalls == 0 {
		stalls = 3
	}

	if np.Time.Position != w.last {
		w.last, w.same = np.Time.Position, 0

		return false
	}

	w.same++

	// Position 0 is buffering, not the end.
	atEnd := np.Time.Position > 0 && (np.Time.Total == 0 || np.Time.Position >= np.Time.Total-1)

	return w.same >= stalls && atEnd
}
