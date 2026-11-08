package store

import (
	"context"
	"encoding/json"
)

// SceneAction is one step of a scene for one device. Empty fields are left
// alone; Power false sends the device to standby and skips the rest.
type SceneAction struct {
	DeviceID      string `json:"device_id"`
	Power         *bool  `json:"power,omitempty"`
	Source        string `json:"source,omitempty"` // e.g. PRODUCT, AUX, BLUETOOTH
	SourceAccount string `json:"source_account,omitempty"`
	Preset        int    `json:"preset,omitempty"`     // 1..6
	StationID     string `json:"station_id,omitempty"` // stored station
	Volume        *int   `json:"volume,omitempty"`
	AudioMode     string `json:"audio_mode,omitempty"` // e.g. AUDIO_MODE_DIALOG
}

// Scene is a named list of actions.
type Scene struct {
	ID      int64         `json:"id"`
	Name    string        `json:"name"`
	Actions []SceneAction `json:"actions"`
}

// SaveScene inserts (ID 0) or updates a scene and returns its ID.
func (s *Store) SaveScene(ctx context.Context, sc Scene) (int64, error) {
	if sc.Actions == nil {
		sc.Actions = []SceneAction{}
	}

	raw, err := json.Marshal(sc.Actions)
	if err != nil {
		return 0, err
	}

	if sc.ID == 0 {
		res, err := s.DB.ExecContext(ctx, "INSERT INTO scenes(name, actions) VALUES(?, ?)", sc.Name, string(raw))
		if err != nil {
			return 0, err
		}

		return res.LastInsertId()
	}

	res, err := s.DB.ExecContext(ctx, "UPDATE scenes SET name = ?, actions = ? WHERE id = ?", sc.Name, string(raw), sc.ID)
	if err != nil {
		return 0, err
	}

	if n, _ := res.RowsAffected(); n == 0 {
		return 0, ErrNotFound
	}

	return sc.ID, nil
}

// GetScene loads one scene.
func (s *Store) GetScene(ctx context.Context, id int64) (Scene, error) {
	list, err := s.queryScenes(ctx, " WHERE id = ?", id)
	if err != nil {
		return Scene{}, err
	}

	if len(list) == 0 {
		return Scene{}, ErrNotFound
	}

	return list[0], nil
}

// ListScenes returns all scenes by name.
func (s *Store) ListScenes(ctx context.Context) ([]Scene, error) { return s.queryScenes(ctx, "") }

func (s *Store) queryScenes(ctx context.Context, where string, args ...any) ([]Scene, error) {
	rows, err := s.DB.QueryContext(ctx, "SELECT id, name, actions FROM scenes"+where+" ORDER BY name, id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Scene{}

	for rows.Next() {
		var (
			sc  Scene
			raw string
		)

		if err := rows.Scan(&sc.ID, &sc.Name, &raw); err != nil {
			return nil, err
		}

		if err := json.Unmarshal([]byte(raw), &sc.Actions); err != nil {
			return nil, err
		}

		out = append(out, sc)
	}

	return out, rows.Err()
}

// DeleteScene removes a scene.
func (s *Store) DeleteScene(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, "DELETE FROM scenes WHERE id = ?", id)
	if err != nil {
		return err
	}

	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}

	return nil
}
