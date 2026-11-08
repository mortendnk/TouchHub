// Package store is the SQLite persistence layer (pure Go, modernc.org/sqlite).
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite" // driver
)

// ErrNotFound is returned when a row does not exist.
var ErrNotFound = errors.New("not found")

// Store wraps the database handle.
type Store struct {
	DB *sql.DB
}

// Open opens (and migrates) the database at path. Use ":memory:" in tests.
func Open(path string) (*Store, error) {
	var dsn string
	if path != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			return nil, err
		}

		dsn = "file:" + path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)"
	} else {
		dsn = "file::memory:?_pragma=foreign_keys(1)"
	}

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}

	if path == ":memory:" {
		db.SetMaxOpenConns(1) // each connection would get its own memory DB
	}

	s := &Store{DB: db}
	if err := s.migrate(context.Background()); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}

	return s, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.DB.Close() }

var migrations = []string{
	// 1: devices, backups, migration runs, stations, settings, firmware opt-in
	`CREATE TABLE devices (
		device_id   TEXT PRIMARY KEY,
		name        TEXT NOT NULL DEFAULT '',
		type        TEXT NOT NULL DEFAULT '',
		host        TEXT NOT NULL DEFAULT '',
		http_port   INTEGER NOT NULL DEFAULT 8090,
		firmware    TEXT NOT NULL DEFAULT '',
		marge_url   TEXT NOT NULL DEFAULT '',
		marge_state TEXT NOT NULL DEFAULT '',
		profile     TEXT NOT NULL DEFAULT 'generic',
		telnet      INTEGER NOT NULL DEFAULT 0,
		ssh         INTEGER NOT NULL DEFAULT 0,
		last_seen   TIMESTAMP,
		created_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
	);
	CREATE TABLE backups (
		id         INTEGER PRIMARY KEY AUTOINCREMENT,
		device_id  TEXT NOT NULL,
		reason     TEXT NOT NULL DEFAULT '',
		path       TEXT NOT NULL DEFAULT '',
		snapshot   TEXT NOT NULL,
		created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
	);
	CREATE INDEX backups_device ON backups(device_id, created_at);
	CREATE TABLE migration_runs (
		id          INTEGER PRIMARY KEY AUTOINCREMENT,
		device_id   TEXT NOT NULL,
		kind        TEXT NOT NULL,            -- migrate | revert
		method      TEXT NOT NULL DEFAULT '', -- telnet | ssh | usb
		status      TEXT NOT NULL,            -- running | succeeded | failed | needs_usb
		backup_id   INTEGER REFERENCES backups(id),
		log         TEXT NOT NULL DEFAULT '',
		result      TEXT NOT NULL DEFAULT '{}',
		started_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		finished_at TIMESTAMP
	);
	CREATE TABLE stations (
		id         TEXT PRIMARY KEY,
		name       TEXT NOT NULL,
		stream_url TEXT NOT NULL,
		image_url  TEXT NOT NULL DEFAULT '',
		homepage   TEXT NOT NULL DEFAULT '',
		country    TEXT NOT NULL DEFAULT '',
		tags       TEXT NOT NULL DEFAULT '',
		codec      TEXT NOT NULL DEFAULT '',
		hls        INTEGER NOT NULL DEFAULT 0,
		source     TEXT NOT NULL DEFAULT '',  -- radiobrowser | import | manual
		favorite   INTEGER NOT NULL DEFAULT 0,
		created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
	);
	CREATE UNIQUE INDEX stations_stream ON stations(stream_url);
	CREATE TABLE settings (
		key   TEXT PRIMARY KEY,
		value TEXT NOT NULL
	);
	CREATE TABLE firmware_optin (
		device_id   TEXT PRIMARY KEY,
		file        TEXT NOT NULL,
		approved_by TEXT NOT NULL DEFAULT '',
		approved_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		served_at   TIMESTAMP
	);
	CREATE TABLE stats_counters (
		name  TEXT PRIMARY KEY,
		count INTEGER NOT NULL DEFAULT 0
	);`,
	// 2: multiroom groups and per-client API keys
	`CREATE TABLE groups (
		id         INTEGER PRIMARY KEY AUTOINCREMENT,
		name       TEXT NOT NULL,
		master_id  TEXT NOT NULL,
		members    TEXT NOT NULL DEFAULT '[]', -- JSON array of device IDs, master excluded
		persistent INTEGER NOT NULL DEFAULT 0, -- re-form after reboots or Wi-Fi loss
		active     INTEGER NOT NULL DEFAULT 0, -- the user wants it formed right now
		created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
	);
	CREATE TABLE api_keys (
		id         INTEGER PRIMARY KEY AUTOINCREMENT,
		name       TEXT NOT NULL,
		prefix     TEXT NOT NULL,
		hash       TEXT NOT NULL UNIQUE,
		created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		last_used  TIMESTAMP
	);`,
	// 3: scenes
	`CREATE TABLE scenes (
		id         INTEGER PRIMARY KEY AUTOINCREMENT,
		name       TEXT NOT NULL,
		actions    TEXT NOT NULL DEFAULT '[]', -- JSON array of scene actions
		created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
	);`,
	// 4: sleep timers and alarms
	`CREATE TABLE timers (
		id         INTEGER PRIMARY KEY AUTOINCREMENT,
		kind       TEXT NOT NULL,              -- sleep | alarm
		device_id  TEXT NOT NULL,
		at         TIMESTAMP,                  -- sleep
		time       TEXT NOT NULL DEFAULT '',   -- alarm HH:MM
		days       TEXT NOT NULL DEFAULT '[]', -- alarm ISO weekdays
		preset     INTEGER NOT NULL DEFAULT 0,
		station_id TEXT NOT NULL DEFAULT '',
		volume     INTEGER,
		enabled    INTEGER NOT NULL DEFAULT 1,
		last_fired TIMESTAMP
	);`,
	// 5: gentle alarms and sleep timers
	`ALTER TABLE timers ADD COLUMN fade INTEGER NOT NULL DEFAULT 0;`,
}

func (s *Store) migrate(ctx context.Context) error {
	var version int
	if err := s.DB.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}

	for i := version; i < len(migrations); i++ {
		tx, err := s.DB.BeginTx(ctx, nil)
		if err != nil {
			return err
		}

		if _, err := tx.ExecContext(ctx, migrations[i]); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("migration %d: %w", i+1, err)
		}

		if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", i+1)); err != nil {
			_ = tx.Rollback()
			return err
		}

		if err := tx.Commit(); err != nil {
			return err
		}
	}

	return nil
}

// --- settings ---

// GetSetting returns a setting or ErrNotFound.
func (s *Store) GetSetting(ctx context.Context, key string) (string, error) {
	var v string

	err := s.DB.QueryRowContext(ctx, "SELECT value FROM settings WHERE key = ?", key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}

	return v, err
}

// SetSetting upserts a setting.
func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	_, err := s.DB.ExecContext(ctx, "INSERT INTO settings(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value", key, value)
	return err
}

// --- devices ---

// Device is a known speaker.
type Device struct {
	DeviceID   string
	Name       string
	Type       string
	Host       string
	HTTPPort   int
	Firmware   string
	MargeURL   string
	MargeState string
	Profile    string
	Telnet     bool
	SSH        bool
	LastSeen   time.Time
}

// UpsertDevice inserts or updates a device by ID.
func (s *Store) UpsertDevice(ctx context.Context, d Device) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO devices(device_id, name, type, host, http_port, firmware, marge_url, marge_state, profile, telnet, ssh, last_seen)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(device_id) DO UPDATE SET name=excluded.name, type=excluded.type, host=excluded.host, http_port=excluded.http_port,
		firmware=excluded.firmware, marge_url=excluded.marge_url, marge_state=excluded.marge_state, profile=excluded.profile,
		telnet=excluded.telnet, ssh=excluded.ssh, last_seen=excluded.last_seen`,
		d.DeviceID, d.Name, d.Type, d.Host, d.HTTPPort, d.Firmware, d.MargeURL, d.MargeState, d.Profile, d.Telnet, d.SSH, d.LastSeen.UTC())

	return err
}

// UpdateDeviceHost records a new address of a known device.
func (s *Store) UpdateDeviceHost(ctx context.Context, id, host string, port int) error {
	_, err := s.DB.ExecContext(ctx, "UPDATE devices SET host = ?, http_port = ?, last_seen = CURRENT_TIMESTAMP WHERE device_id = ?", host, port, id)
	return err
}

// DeleteDevice forgets a device (backups and runs are kept).
func (s *Store) DeleteDevice(ctx context.Context, id string) error {
	res, err := s.DB.ExecContext(ctx, "DELETE FROM devices WHERE device_id = ?", id)
	if err != nil {
		return err
	}

	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}

	return nil
}

// GetDevice loads one device.
func (s *Store) GetDevice(ctx context.Context, id string) (Device, error) {
	rows, err := s.queryDevices(ctx, "WHERE device_id = ?", id)
	if err != nil {
		return Device{}, err
	}

	if len(rows) == 0 {
		return Device{}, ErrNotFound
	}

	return rows[0], nil
}

// ListDevices returns all devices ordered by name.
func (s *Store) ListDevices(ctx context.Context) ([]Device, error) {
	return s.queryDevices(ctx, "ORDER BY name, device_id")
}

func (s *Store) queryDevices(ctx context.Context, where string, args ...any) ([]Device, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT device_id, name, type, host, http_port, firmware, marge_url, marge_state, profile, telnet, ssh, last_seen
		FROM devices `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Device

	for rows.Next() {
		var (
			d    Device
			seen sql.NullTime
		)

		if err := rows.Scan(&d.DeviceID, &d.Name, &d.Type, &d.Host, &d.HTTPPort, &d.Firmware, &d.MargeURL, &d.MargeState,
			&d.Profile, &d.Telnet, &d.SSH, &seen); err != nil {
			return nil, err
		}

		d.LastSeen = seen.Time
		out = append(out, d)
	}

	return out, rows.Err()
}

// --- backups ---

// Backup is a stored device snapshot.
type Backup struct {
	ID        int64
	DeviceID  string
	Reason    string
	Path      string
	Snapshot  string // JSON
	CreatedAt time.Time
}

// AddBackup stores a snapshot and returns its ID.
func (s *Store) AddBackup(ctx context.Context, b Backup) (int64, error) {
	res, err := s.DB.ExecContext(ctx, "INSERT INTO backups(device_id, reason, path, snapshot) VALUES(?,?,?,?)", b.DeviceID, b.Reason, b.Path, b.Snapshot)
	if err != nil {
		return 0, err
	}

	return res.LastInsertId()
}

// GetBackup loads a backup by ID.
func (s *Store) GetBackup(ctx context.Context, id int64) (Backup, error) {
	var b Backup

	err := s.DB.QueryRowContext(ctx, "SELECT id, device_id, reason, path, snapshot, created_at FROM backups WHERE id = ?", id).
		Scan(&b.ID, &b.DeviceID, &b.Reason, &b.Path, &b.Snapshot, &b.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return b, ErrNotFound
	}

	return b, err
}

// ListBackups returns a device's backups, newest first.
func (s *Store) ListBackups(ctx context.Context, deviceID string) ([]Backup, error) {
	q, args := "SELECT id, device_id, reason, path, snapshot, created_at FROM backups", []any{}
	if deviceID != "" {
		q, args = q+" WHERE device_id = ?", append(args, deviceID)
	}

	rows, err := s.DB.QueryContext(ctx, q+" ORDER BY id DESC", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Backup

	for rows.Next() {
		var b Backup
		if err := rows.Scan(&b.ID, &b.DeviceID, &b.Reason, &b.Path, &b.Snapshot, &b.CreatedAt); err != nil {
			return nil, err
		}

		out = append(out, b)
	}

	return out, rows.Err()
}

// --- migration runs ---

// MigrationRun records one migrate or revert attempt.
type MigrationRun struct {
	ID         int64
	DeviceID   string
	Kind       string
	Method     string
	Status     string
	BackupID   sql.NullInt64
	Log        string
	Result     string // JSON
	StartedAt  time.Time
	FinishedAt sql.NullTime
}

// StartRun inserts a running migration run.
func (s *Store) StartRun(ctx context.Context, deviceID, kind string) (int64, error) {
	res, err := s.DB.ExecContext(ctx, "INSERT INTO migration_runs(device_id, kind, status) VALUES(?,?,'running')", deviceID, kind)
	if err != nil {
		return 0, err
	}

	return res.LastInsertId()
}

// FinishRun stores the outcome of a run.
func (s *Store) FinishRun(ctx context.Context, id int64, method, status string, backupID int64, log, resultJSON string) error {
	var b any
	if backupID > 0 {
		b = backupID
	}

	_, err := s.DB.ExecContext(ctx, "UPDATE migration_runs SET method=?, status=?, backup_id=?, log=?, result=?, finished_at=CURRENT_TIMESTAMP WHERE id=?",
		method, status, b, log, resultJSON, id)

	return err
}

// GetRun loads a run.
func (s *Store) GetRun(ctx context.Context, id int64) (MigrationRun, error) {
	var r MigrationRun

	err := s.DB.QueryRowContext(ctx, `SELECT id, device_id, kind, method, status, backup_id, log, result, started_at, finished_at
		FROM migration_runs WHERE id = ?`, id).
		Scan(&r.ID, &r.DeviceID, &r.Kind, &r.Method, &r.Status, &r.BackupID, &r.Log, &r.Result, &r.StartedAt, &r.FinishedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrNotFound
	}

	return r, err
}

// --- counters ---

// IncCounter adds one to a named counter.
func (s *Store) IncCounter(ctx context.Context, name string) error {
	_, err := s.DB.ExecContext(ctx, "INSERT INTO stats_counters(name, count) VALUES(?, 1) ON CONFLICT(name) DO UPDATE SET count = count + 1", name)
	return err
}

// Counters returns all counters.
func (s *Store) Counters(ctx context.Context) (map[string]int64, error) {
	rows, err := s.DB.QueryContext(ctx, "SELECT name, count FROM stats_counters")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[string]int64{}

	for rows.Next() {
		var (
			n string
			c int64
		)

		if err := rows.Scan(&n, &c); err != nil {
			return nil, err
		}

		out[n] = c
	}

	return out, rows.Err()
}
