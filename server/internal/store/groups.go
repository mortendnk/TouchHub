package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"
)

// Group is a stored multiroom group: one master and its members.
type Group struct {
	ID         int64    `json:"id"`
	Name       string   `json:"name"`
	MasterID   string   `json:"master_id"`
	Members    []string `json:"members"`
	Persistent bool     `json:"persistent"`
	Active     bool     `json:"active"`
}

// SaveGroup inserts (ID 0) or updates a group and returns its ID.
func (s *Store) SaveGroup(ctx context.Context, g Group) (int64, error) {
	if g.Members == nil {
		g.Members = []string{}
	}

	members, err := json.Marshal(g.Members)
	if err != nil {
		return 0, err
	}

	if g.ID == 0 {
		res, err := s.DB.ExecContext(ctx, "INSERT INTO groups(name, master_id, members, persistent, active) VALUES(?,?,?,?,?)",
			g.Name, g.MasterID, string(members), g.Persistent, g.Active)
		if err != nil {
			return 0, err
		}

		return res.LastInsertId()
	}

	res, err := s.DB.ExecContext(ctx, "UPDATE groups SET name=?, master_id=?, members=?, persistent=?, active=? WHERE id=?",
		g.Name, g.MasterID, string(members), g.Persistent, g.Active, g.ID)
	if err != nil {
		return 0, err
	}

	if n, _ := res.RowsAffected(); n == 0 {
		return 0, ErrNotFound
	}

	return g.ID, nil
}

// SetGroupActive flips the active flag.
func (s *Store) SetGroupActive(ctx context.Context, id int64, active bool) error {
	res, err := s.DB.ExecContext(ctx, "UPDATE groups SET active=? WHERE id=?", active, id)
	if err != nil {
		return err
	}

	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}

	return nil
}

// GetGroup loads one group.
func (s *Store) GetGroup(ctx context.Context, id int64) (Group, error) {
	list, err := s.queryGroups(ctx, " WHERE id = ?", id)
	if err != nil {
		return Group{}, err
	}

	if len(list) == 0 {
		return Group{}, ErrNotFound
	}

	return list[0], nil
}

// ListGroups returns all groups by name.
func (s *Store) ListGroups(ctx context.Context) ([]Group, error) {
	return s.queryGroups(ctx, "")
}

func (s *Store) queryGroups(ctx context.Context, where string, args ...any) ([]Group, error) {
	rows, err := s.DB.QueryContext(ctx, "SELECT id, name, master_id, members, persistent, active FROM groups"+where+" ORDER BY name, id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Group{}

	for rows.Next() {
		var (
			g       Group
			members string
		)

		if err := rows.Scan(&g.ID, &g.Name, &g.MasterID, &members, &g.Persistent, &g.Active); err != nil {
			return nil, err
		}

		if err := json.Unmarshal([]byte(members), &g.Members); err != nil {
			return nil, err
		}

		out = append(out, g)
	}

	return out, rows.Err()
}

// DeleteGroup removes a group.
func (s *Store) DeleteGroup(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, "DELETE FROM groups WHERE id = ?", id)
	if err != nil {
		return err
	}

	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}

	return nil
}

// --- API keys for clients (the admin key lives in settings) ---

// APIKey describes a client key; the secret itself is only shown once.
type APIKey struct {
	ID        int64      `json:"id"`
	Name      string     `json:"name"`
	Prefix    string     `json:"prefix"`
	CreatedAt time.Time  `json:"created_at"`
	LastUsed  *time.Time `json:"last_used,omitempty"`
}

// HashKey is the stored form of a client key.
func HashKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

// AddAPIKey stores a client key by hash.
func (s *Store) AddAPIKey(ctx context.Context, name, key string) (APIKey, error) {
	prefix := key
	if len(prefix) > 7 {
		prefix = prefix[:7]
	}

	res, err := s.DB.ExecContext(ctx, "INSERT INTO api_keys(name, prefix, hash) VALUES(?,?,?)", name, prefix, HashKey(key))
	if err != nil {
		return APIKey{}, err
	}

	id, err := res.LastInsertId()
	if err != nil {
		return APIKey{}, err
	}

	return APIKey{ID: id, Name: name, Prefix: prefix, CreatedAt: time.Now().UTC()}, nil
}

// LookupAPIKey reports whether key is a known client key and records its use.
func (s *Store) LookupAPIKey(ctx context.Context, key string) (bool, error) {
	var id int64

	err := s.DB.QueryRowContext(ctx, "SELECT id FROM api_keys WHERE hash = ?", HashKey(key)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	_, _ = s.DB.ExecContext(ctx, "UPDATE api_keys SET last_used = CURRENT_TIMESTAMP WHERE id = ?", id)

	return true, nil
}

// ListAPIKeys returns the client keys without secrets.
func (s *Store) ListAPIKeys(ctx context.Context) ([]APIKey, error) {
	rows, err := s.DB.QueryContext(ctx, "SELECT id, name, prefix, created_at, last_used FROM api_keys ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []APIKey{}

	for rows.Next() {
		var (
			k    APIKey
			used sql.NullTime
		)

		if err := rows.Scan(&k.ID, &k.Name, &k.Prefix, &k.CreatedAt, &used); err != nil {
			return nil, err
		}

		if used.Valid {
			t := used.Time
			k.LastUsed = &t
		}

		out = append(out, k)
	}

	return out, rows.Err()
}

// DeleteAPIKey revokes a client key.
func (s *Store) DeleteAPIKey(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, "DELETE FROM api_keys WHERE id = ?", id)
	if err != nil {
		return err
	}

	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}

	return nil
}
