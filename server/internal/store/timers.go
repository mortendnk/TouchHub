package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"
)

// Timer is a sleep timer (one shot at At) or an alarm (Time on Days).
type Timer struct {
	ID        int64      `json:"id"`
	Kind      string     `json:"kind"` // sleep | alarm
	DeviceID  string     `json:"device_id"`
	At        *time.Time `json:"at,omitempty"`   // sleep: when to switch off
	Time      string     `json:"time,omitempty"` // alarm: "07:00" in the server time zone
	Days      []int      `json:"days,omitempty"` // alarm: ISO weekdays 1 (Mon) .. 7 (Sun)
	Preset    int        `json:"preset,omitempty"`
	StationID string     `json:"station_id,omitempty"`
	Volume    *int       `json:"volume,omitempty"`
	// Fade in minutes: an alarm starts quiet and rises to Volume, a sleep
	// timer turns the volume down during the last minutes.
	Fade      int        `json:"fade,omitempty"`
	Enabled   bool       `json:"enabled"`
	LastFired *time.Time `json:"last_fired,omitempty"`
}

// SaveTimer inserts a timer and returns its ID.
func (s *Store) SaveTimer(ctx context.Context, t Timer) (int64, error) {
	days, err := json.Marshal(t.Days)
	if err != nil {
		return 0, err
	}

	res, err := s.DB.ExecContext(ctx, `INSERT INTO timers(kind, device_id, at, time, days, preset, station_id, volume, fade, enabled)
		VALUES(?,?,?,?,?,?,?,?,?,?)`, t.Kind, t.DeviceID, t.At, t.Time, string(days), t.Preset, t.StationID, t.Volume, t.Fade, t.Enabled)
	if err != nil {
		return 0, err
	}

	return res.LastInsertId()
}

// ListTimers returns all timers.
func (s *Store) ListTimers(ctx context.Context) ([]Timer, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, kind, device_id, at, time, days, preset, station_id, volume, fade, enabled, last_fired
		FROM timers ORDER BY kind DESC, time, at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Timer{}

	for rows.Next() {
		var (
			t         Timer
			at, fired sql.NullTime
			days      string
			volume    sql.NullInt64
		)

		if err := rows.Scan(&t.ID, &t.Kind, &t.DeviceID, &at, &t.Time, &days, &t.Preset, &t.StationID, &volume, &t.Fade, &t.Enabled, &fired); err != nil {
			return nil, err
		}

		if at.Valid {
			v := at.Time
			t.At = &v
		}

		if fired.Valid {
			v := fired.Time
			t.LastFired = &v
		}

		if volume.Valid {
			v := int(volume.Int64)
			t.Volume = &v
		}

		_ = json.Unmarshal([]byte(days), &t.Days)
		out = append(out, t)
	}

	return out, rows.Err()
}

// MarkTimerFired records when an alarm last rang.
func (s *Store) MarkTimerFired(ctx context.Context, id int64, at time.Time) error {
	_, err := s.DB.ExecContext(ctx, "UPDATE timers SET last_fired = ? WHERE id = ?", at, id)
	return err
}

// DeleteTimer removes a timer.
func (s *Store) DeleteTimer(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, "DELETE FROM timers WHERE id = ?", id)
	if err != nil {
		return err
	}

	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}

	return nil
}
