package db

import (
	"database/sql"
	"errors"
	"strings"
	"time"
)

// icons: what a program looks like, by its exe in lower case. colors: which
// color of the palette a program has, so it keeps it from day to day.
const programsSchema = `
	CREATE TABLE IF NOT EXISTS icons (
		process  TEXT PRIMARY KEY,
		png      BLOB    NOT NULL,
		saved_at INTEGER NOT NULL
	);
	CREATE TABLE IF NOT EXISTS colors (
		program TEXT PRIMARY KEY,
		slot    INTEGER NOT NULL
	);
`

// ProgramTime is a program and the time spent in it.
type ProgramTime struct {
	Process string
	Recent  time.Duration // since the asked moment
	HasIcon bool
}

// Programs lists every recorded program with its time since then.
func Programs(since time.Time) ([]ProgramTime, error) {
	rows, err := conn.Query(`
		SELECT a.process_name, a.recent, i.process IS NOT NULL FROM (
			SELECT process_name, SUM(CASE WHEN started_at >= ? THEN ended_at - started_at ELSE 0 END) AS recent
			FROM activity WHERE process_name <> '' GROUP BY process_name
		) a LEFT JOIN icons i ON i.process = lower(a.process_name)
		ORDER BY a.recent DESC, a.process_name`, since.UnixMilli())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ProgramTime
	for rows.Next() {
		var p ProgramTime
		var ms int64
		if err := rows.Scan(&p.Process, &ms, &p.HasIcon); err != nil {
			return nil, err
		}
		p.Recent = time.Duration(ms) * time.Millisecond
		out = append(out, p)
	}
	return out, rows.Err()
}

// ProgramsWithoutIcon lists recorded programs in lower case.
func ProgramsWithoutIcon() ([]string, error) {
	all, err := Programs(time.Now())
	if err != nil {
		return nil, err
	}
	var out []string
	for _, p := range all {
		if !p.HasIcon {
			out = append(out, strings.ToLower(p.Process))
		}
	}
	return out, nil
}

// IconSavedAt is when a program's icon was read, or zero.
func IconSavedAt(process string) (time.Time, error) {
	var ms int64
	err := conn.QueryRow(`SELECT saved_at FROM icons WHERE process = ?`, process).Scan(&ms)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, nil
	}
	return time.UnixMilli(ms), err
}

// SaveIcon stores the icon of a program, process in lower case.
func SaveIcon(process string, png []byte) error {
	_, err := conn.Exec(`INSERT OR REPLACE INTO icons (process, png, saved_at) VALUES (?, ?, ?)`,
		process, png, time.Now().UnixMilli())
	return err
}

// Icon returns the icon of a program, or nil.
func Icon(process string) ([]byte, error) {
	var png []byte
	err := conn.QueryRow(`SELECT png FROM icons WHERE process = ?`, strings.ToLower(process)).Scan(&png)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return png, err
}

// Colors returns the color slots of the programs, from 1.
func Colors() (map[string]int, error) {
	rows, err := conn.Query(`SELECT program, slot FROM colors`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var name string
		var slot int
		if err := rows.Scan(&name, &slot); err != nil {
			return nil, err
		}
		out[name] = slot
	}
	return out, rows.Err()
}

// SaveColors replaces the color slots.
func SaveColors(slots map[string]int) error {
	tx, err := conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM colors`); err != nil {
		return err
	}
	for name, slot := range slots {
		if _, err := tx.Exec(`INSERT INTO colors (program, slot) VALUES (?, ?)`, name, slot); err != nil {
			return err
		}
	}
	return tx.Commit()
}
