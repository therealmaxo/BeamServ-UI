// Package store keeps everything BeamServ-UI remembers in SQLite files: one for the website
// (accounts, sessions, log, notifications) and one per game server (mods, jobs, sources).
package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

// open brings the file to the newest layout. Each migration runs once, in order;
// the number of finished ones is kept in the file itself.
func open(path string, migrations []string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	options := url.Values{"_pragma": {"busy_timeout(20000)", "journal_mode(WAL)", "synchronous(NORMAL)"}, "_txlock": {"immediate"}}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?"+options.Encode())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	if err := migrate(db, path, migrations); err != nil {
		db.Close()
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return db, nil
}

func migrate(db *sql.DB, path string, migrations []string) error {
	var done int
	if err := db.QueryRow("PRAGMA user_version").Scan(&done); err != nil {
		return err
	}
	if done > len(migrations) {
		return errors.New("was written by a newer version of BeamServ-UI")
	}
	if done > 0 && done < len(migrations) {
		backup := fmt.Sprintf("%s.before-v%d", path, len(migrations))
		os.Remove(backup)
		if _, err := db.Exec("VACUUM INTO ?", backup); err != nil {
			return fmt.Errorf("backup: %w", err)
		}
	}
	for ; done < len(migrations); done++ {
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		_, err = tx.Exec(migrations[done])
		if err == nil {
			_, err = tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", done+1))
		}
		if err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

type scanner interface{ Scan(...any) error }

// list runs a query and turns every row into a T.
func list[T any](db *sql.DB, scan func(scanner) (T, error), query string, args ...any) ([]T, error) {
	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// first returns nil if there is no such row.
func first[T any](db *sql.DB, scan func(scanner) (T, error), query string, args ...any) (*T, error) {
	v, err := scan(db.QueryRow(query, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// asJSON lets database/sql read and write any value as JSON text.
type asJSON struct{ value any }

func (j asJSON) Scan(src any) error {
	switch v := src.(type) {
	case string:
		return json.Unmarshal([]byte(v), j.value)
	case []byte:
		return json.Unmarshal(v, j.value)
	}
	return nil
}

func toJSON(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err) // only plain data is stored
	}
	return string(raw)
}

// settings are single values by name.
type settings struct{ db *sql.DB }

// Get reads a value. If it was never set, into stays as it is.
func (s settings) Get(key string, into any) {
	err := s.db.QueryRow("SELECT value FROM settings WHERE key=?", key).Scan(asJSON{into})
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		slog.Error("reading a setting", "key", key, "error", err)
	}
}

func (s settings) Set(key string, value any) error {
	_, err := s.db.Exec("INSERT INTO settings VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", key, toJSON(value))
	return err
}
