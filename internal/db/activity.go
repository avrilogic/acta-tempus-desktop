package db

import (
	"database/sql"
	"errors"
	"time"

	"screen-dvr/internal/blocks"
	"screen-dvr/internal/tracker"
)

// activity: which window was in front, from when until when. rules: which
// project a window belongs to. bookings: what went to ActaTempus.
const activitySchema = `
	CREATE TABLE IF NOT EXISTS activity (
		id           INTEGER PRIMARY KEY,
		started_at   INTEGER NOT NULL,
		ended_at     INTEGER NOT NULL,
		process_name TEXT    NOT NULL DEFAULT '',
		window_title TEXT    NOT NULL DEFAULT ''
	);
	CREATE INDEX IF NOT EXISTS idx_activity_time ON activity(started_at);
	CREATE TABLE IF NOT EXISTS rules (
		id          INTEGER PRIMARY KEY,
		field       TEXT NOT NULL,
		pattern     TEXT NOT NULL,
		project_id  TEXT NOT NULL,
		project     TEXT NOT NULL DEFAULT '',
		activity_id TEXT NOT NULL DEFAULT '',
		description TEXT NOT NULL DEFAULT '',
		private     INTEGER NOT NULL DEFAULT 0,
		unless      TEXT NOT NULL DEFAULT '',
		ahead       INTEGER NOT NULL DEFAULT 0,
		UNIQUE (field, pattern)
	);
	CREATE TABLE IF NOT EXISTS bookings (
		request_id   TEXT PRIMARY KEY,
		started_at   INTEGER NOT NULL,
		ended_at     INTEGER NOT NULL,
		project      TEXT    NOT NULL DEFAULT '',
		description  TEXT    NOT NULL DEFAULT '',
		entry_id     TEXT    NOT NULL DEFAULT '',
		operation_id TEXT    NOT NULL DEFAULT '',
		created_at   INTEGER NOT NULL
	);
	CREATE INDEX IF NOT EXISTS idx_bookings_time ON bookings(started_at);
`

// Activity stores the segments of the tracker.
type Activity struct{}

var _ tracker.Store = Activity{}

// Begin implements tracker.Store.
func (Activity) Begin(start time.Time, s tracker.Sample) (int64, error) {
	res, err := conn.Exec(`INSERT INTO activity (started_at, ended_at, process_name, window_title) VALUES (?, ?, ?, ?)`,
		start.UnixMilli(), start.UnixMilli(), s.Process, s.Title)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// Extend implements tracker.Store.
func (Activity) Extend(id int64, end time.Time) error {
	_, err := conn.Exec(`UPDATE activity SET ended_at = ? WHERE id = ?`, end.UnixMilli(), id)
	return err
}

// Trim implements tracker.Store. A segment longer than a day does not exist,
// so the index on started_at bounds the search.
func (Activity) Trim(at time.Time) error {
	ms := at.UnixMilli()
	if _, err := conn.Exec(`DELETE FROM activity WHERE started_at >= ?`, ms); err != nil {
		return err
	}
	_, err := conn.Exec(`UPDATE activity SET ended_at = ? WHERE started_at >= ? AND ended_at > ?`,
		ms, at.AddDate(0, 0, -2).UnixMilli(), ms)
	return err
}

// ActivityBetween returns the segments that touch [from, to), cut to it.
func ActivityBetween(from, to time.Time) ([]blocks.Segment, error) {
	rows, err := conn.Query(`
		SELECT started_at, ended_at, process_name, window_title FROM activity
		WHERE started_at >= ? AND started_at < ? AND ended_at > ?
		ORDER BY started_at`, from.AddDate(0, 0, -2).UnixMilli(), to.UnixMilli(), from.UnixMilli())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []blocks.Segment
	for rows.Next() {
		var a, b int64
		var s blocks.Segment
		if err := rows.Scan(&a, &b, &s.Process, &s.Title); err != nil {
			return nil, err
		}
		s.Start, s.End = time.UnixMilli(max(a, from.UnixMilli())), time.UnixMilli(min(b, to.UnixMilli()))
		if s.End.After(s.Start) {
			out = append(out, s)
		}
	}
	return out, rows.Err()
}

// FirstActivity is the start of the oldest segment, or zero.
func FirstActivity() (time.Time, error) {
	var ms *int64
	err := conn.QueryRow(`SELECT MIN(started_at) FROM activity`).Scan(&ms)
	if err != nil || ms == nil {
		return time.Time{}, err
	}
	return time.UnixMilli(*ms), nil
}

// userVersionBackfilled marks a database whose old screenshots have been
// turned into times once.
const userVersionBackfilled = 1

// Backfill estimates the times before the tracker existed from the
// screenshots: consecutive images up to maxGap apart are time spent in the
// window of the first. It runs once per database and returns the number of
// segments.
func Backfill(maxGap time.Duration) (int, error) {
	var version int
	if err := conn.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return 0, err
	}
	if version >= userVersionBackfilled {
		return 0, nil
	}
	first, err := FirstActivity()
	if err != nil {
		return 0, err
	}
	until := time.Now().UnixMilli()
	if !first.IsZero() {
		until = first.UnixMilli()
	}
	segs, err := estimate(until, maxGap)
	if err != nil {
		return 0, err
	}
	tx, err := conn.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	ins, err := tx.Prepare(`INSERT INTO activity (started_at, ended_at, process_name, window_title) VALUES (?, ?, ?, ?)`)
	if err != nil {
		return 0, err
	}
	defer ins.Close()
	for _, s := range segs {
		if _, err := ins.Exec(s.Start.UnixMilli(), s.End.UnixMilli(), s.Process, s.Title); err != nil {
			return 0, err
		}
	}
	if _, err := tx.Exec(`PRAGMA user_version = 1`); err != nil {
		return 0, err
	}
	return len(segs), tx.Commit()
}

func estimate(until int64, maxGap time.Duration) ([]blocks.Segment, error) {
	rows, err := conn.Query(`SELECT captured_at, process_name, window_title FROM screenshots
		WHERE captured_at < ? ORDER BY captured_at, id`, until)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []blocks.Segment
	var cur blocks.Segment
	flush := func() {
		if cur.End.After(cur.Start) {
			out = append(out, cur)
		}
	}
	for rows.Next() {
		var ms int64
		var p, title string
		if err := rows.Scan(&ms, &p, &title); err != nil {
			return nil, err
		}
		t := time.UnixMilli(ms)
		title = tracker.CleanTitle(title)
		if !cur.End.IsZero() && t.Sub(cur.End) <= maxGap {
			cur.End = t
			if cur.Process == p && cur.Title == title {
				continue
			}
		}
		flush()
		cur = blocks.Segment{Start: t, End: t, Process: p, Title: title}
	}
	flush()
	return out, rows.Err()
}

// CleanupActivity deletes times older than days.
func CleanupActivity(days int) (int64, error) {
	return deleteActivity(`ended_at < ?`, time.Now().AddDate(0, 0, -days).UnixMilli())
}

// DeleteActivityRange deletes the times that start within [fromMs, toMs].
func DeleteActivityRange(fromMs, toMs int64) (int64, error) {
	return deleteActivity(`started_at >= ? AND started_at <= ?`, fromMs, toMs)
}

func deleteActivity(where string, args ...any) (int64, error) {
	res, err := conn.Exec(`DELETE FROM activity WHERE `+where, args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// newRuleColumns came after version 2.2; a database from before gets them.
var newRuleColumns = [][2]string{
	{"private", "INTEGER NOT NULL DEFAULT 0"}, {"unless", "TEXT NOT NULL DEFAULT ''"}, {"ahead", "INTEGER NOT NULL DEFAULT 0"},
}

// addColumns gives a table the columns that it does not have yet.
func addColumns(table string, columns [][2]string) error {
	for _, c := range columns {
		var n int
		err := conn.QueryRow(`SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ?`, table, c[0]).Scan(&n)
		if err == nil && n == 0 {
			_, err = conn.Exec(`ALTER TABLE ` + table + ` ADD COLUMN ` + c[0] + ` ` + c[1])
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// Rules lists the rules by project and pattern, the private ones at the end.
func Rules() ([]blocks.Rule, error) {
	rows, err := conn.Query(`SELECT id, field, pattern, project_id, project, activity_id, description, private, unless, ahead
		FROM rules ORDER BY private, project, pattern, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []blocks.Rule{}
	for rows.Next() {
		var r blocks.Rule
		if err := rows.Scan(&r.ID, &r.Field, &r.Pattern, &r.ProjectID, &r.Project, &r.ActivityID, &r.Description,
			&r.Private, &r.Unless, &r.First); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SaveRule adds a rule, or replaces the one with the same field and pattern.
func SaveRule(r blocks.Rule) error {
	_, err := conn.Exec(`INSERT INTO rules (field, pattern, project_id, project, activity_id, description, private, unless, ahead)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (field, pattern) DO UPDATE SET project_id = excluded.project_id,
			project = excluded.project, activity_id = excluded.activity_id, description = excluded.description,
			private = excluded.private, unless = excluded.unless, ahead = excluded.ahead`,
		r.Field, r.Pattern, r.ProjectID, r.Project, r.ActivityID, r.Description, r.Private, r.Unless, r.First)
	return err
}

// ErrRuleTaken says that another rule looks for the same already.
var ErrRuleTaken = errors.New("Für diesen Suchtext gibt es schon eine Regel.")

// ChangeRule writes the rule with the id of r anew. One that is gone stays gone.
func ChangeRule(r blocks.Rule) error {
	var taken int
	err := conn.QueryRow(`SELECT COUNT(*) FROM rules WHERE field = ? AND pattern = ? AND id <> ?`,
		r.Field, r.Pattern, r.ID).Scan(&taken)
	if err != nil {
		return err
	}
	if taken > 0 {
		return ErrRuleTaken
	}
	_, err = conn.Exec(`UPDATE rules SET field = ?, pattern = ?, project_id = ?, project = ?, activity_id = ?,
		description = ?, private = ?, unless = ?, ahead = ? WHERE id = ?`,
		r.Field, r.Pattern, r.ProjectID, r.Project, r.ActivityID, r.Description, r.Private, r.Unless, r.First, r.ID)
	return err
}

// DeleteRule removes a rule.
func DeleteRule(id int64) error {
	_, err := conn.Exec(`DELETE FROM rules WHERE id = ?`, id)
	return err
}

// Booking is a block that ActaTempus has accepted.
type Booking struct {
	RequestID   string `json:"requestId"`
	Start       int64  `json:"start"`
	End         int64  `json:"end"`
	Project     string `json:"project"`
	Description string `json:"description"`
	EntryID     string `json:"entryId"`
	OperationID string `json:"operationId"`
}

// SaveBooking remembers a booking.
func SaveBooking(b Booking) error {
	_, err := conn.Exec(`INSERT OR REPLACE INTO bookings
		(request_id, started_at, ended_at, project, description, entry_id, operation_id, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		b.RequestID, b.Start, b.End, b.Project, b.Description, b.EntryID, b.OperationID, time.Now().UnixMilli())
	return err
}

// BookingsBetween lists the bookings that touch [from, to).
func BookingsBetween(from, to time.Time) ([]Booking, error) {
	rows, err := conn.Query(`SELECT request_id, started_at, ended_at, project, description, entry_id, operation_id
		FROM bookings WHERE started_at < ? AND ended_at > ? ORDER BY started_at`, to.UnixMilli(), from.UnixMilli())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Booking{}
	for rows.Next() {
		var b Booking
		if err := rows.Scan(&b.RequestID, &b.Start, &b.End, &b.Project, &b.Description, &b.EntryID, &b.OperationID); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// BookingOperation returns the operation that created an entry, or "".
func BookingOperation(entryID string) (string, error) {
	var op string
	err := conn.QueryRow(`SELECT operation_id FROM bookings WHERE entry_id = ?`, entryID).Scan(&op)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return op, err
}

// DeleteBooking forgets a booking that was taken back.
func DeleteBooking(entryID string) error {
	_, err := conn.Exec(`DELETE FROM bookings WHERE entry_id = ?`, entryID)
	return err
}
