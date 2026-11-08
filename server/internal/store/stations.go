package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
)

// Station is a radio station known to TouchHub.
type Station struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	StreamURL string `json:"stream_url"`
	ImageURL  string `json:"image_url,omitempty"`
	Homepage  string `json:"homepage,omitempty"`
	Country   string `json:"country,omitempty"`
	Tags      string `json:"tags,omitempty"`
	Codec     string `json:"codec,omitempty"`
	HLS       bool   `json:"hls"`
	Source    string `json:"source,omitempty"`
	Favorite  bool   `json:"favorite"`
}

// StationID derives a stable short ID from the stream URL.
func StationID(streamURL string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(streamURL)))
	return hex.EncodeToString(sum[:])[:12]
}

// UpsertStation stores a station keyed by its stream URL and returns it
// with its ID filled in. An existing station keeps its favorite flag.
func (s *Store) UpsertStation(ctx context.Context, st Station) (Station, error) {
	st.StreamURL = strings.TrimSpace(st.StreamURL)
	if st.ID == "" {
		st.ID = StationID(st.StreamURL)
	}

	if st.Name == "" {
		st.Name = st.StreamURL
	}

	if !st.HLS {
		st.HLS = looksLikeHLS(st.StreamURL)
	}

	_, err := s.DB.ExecContext(ctx, `INSERT INTO stations(id, name, stream_url, image_url, homepage, country, tags, codec, hls, source, favorite)
		VALUES(?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET name=excluded.name, image_url=CASE WHEN excluded.image_url != '' THEN excluded.image_url ELSE stations.image_url END,
		homepage=excluded.homepage, country=excluded.country, tags=excluded.tags, codec=excluded.codec, hls=excluded.hls`,
		st.ID, st.Name, st.StreamURL, st.ImageURL, st.Homepage, st.Country, st.Tags, st.Codec, st.HLS, st.Source, st.Favorite)
	if err != nil {
		return st, err
	}

	return s.GetStation(ctx, st.ID)
}

func looksLikeHLS(u string) bool {
	l := strings.ToLower(u)
	if i := strings.IndexByte(l, '?'); i >= 0 {
		l = l[:i]
	}

	return strings.HasSuffix(l, ".m3u8")
}

// GetStation loads a station by ID.
func (s *Store) GetStation(ctx context.Context, id string) (Station, error) {
	var st Station

	err := s.DB.QueryRowContext(ctx, `SELECT id, name, stream_url, image_url, homepage, country, tags, codec, hls, source, favorite
		FROM stations WHERE id = ?`, id).
		Scan(&st.ID, &st.Name, &st.StreamURL, &st.ImageURL, &st.Homepage, &st.Country, &st.Tags, &st.Codec, &st.HLS, &st.Source, &st.Favorite)
	if errors.Is(err, sql.ErrNoRows) {
		return st, ErrNotFound
	}

	return st, err
}

// ListStations returns stations, favorites first.
func (s *Store) ListStations(ctx context.Context, favoritesOnly bool) ([]Station, error) {
	q := `SELECT id, name, stream_url, image_url, homepage, country, tags, codec, hls, source, favorite FROM stations`
	if favoritesOnly {
		q += " WHERE favorite = 1"
	}

	rows, err := s.DB.QueryContext(ctx, q+" ORDER BY favorite DESC, name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Station

	for rows.Next() {
		var st Station
		if err := rows.Scan(&st.ID, &st.Name, &st.StreamURL, &st.ImageURL, &st.Homepage, &st.Country, &st.Tags, &st.Codec,
			&st.HLS, &st.Source, &st.Favorite); err != nil {
			return nil, err
		}

		out = append(out, st)
	}

	return out, rows.Err()
}

// SetFavorite marks or unmarks a station.
func (s *Store) SetFavorite(ctx context.Context, id string, fav bool) error {
	res, err := s.DB.ExecContext(ctx, "UPDATE stations SET favorite = ? WHERE id = ?", fav, id)
	if err != nil {
		return err
	}

	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}

	return nil
}

// RenameStation changes a station's display name.
func (s *Store) RenameStation(ctx context.Context, id, name string) error {
	res, err := s.DB.ExecContext(ctx, "UPDATE stations SET name = ? WHERE id = ?", name, id)
	if err != nil {
		return err
	}

	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}

	return nil
}

// DeleteStation removes a station. Presets on speakers that still point at
// it stop working, so callers should warn first.
func (s *Store) DeleteStation(ctx context.Context, id string) error {
	res, err := s.DB.ExecContext(ctx, "DELETE FROM stations WHERE id = ?", id)
	if err != nil {
		return err
	}

	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}

	return nil
}
