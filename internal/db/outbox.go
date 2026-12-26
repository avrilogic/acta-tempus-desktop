package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// outbox: what was done here and ActaTempus does not know yet, in order.
// cache: what ActaTempus said last, for the time without a connection.
const outboxSchema = `
	CREATE TABLE IF NOT EXISTS outbox (
		id          INTEGER PRIMARY KEY AUTOINCREMENT,
		request_id  TEXT    NOT NULL UNIQUE,
		kind        TEXT    NOT NULL,
		started_at  INTEGER NOT NULL,
		ended_at    INTEGER NOT NULL DEFAULT 0,
		project_id  TEXT    NOT NULL DEFAULT '',
		project     TEXT    NOT NULL DEFAULT '',
		activity_id TEXT    NOT NULL DEFAULT '',
		activity    TEXT    NOT NULL DEFAULT '',
		description TEXT    NOT NULL DEFAULT '',
		pictures    INTEGER NOT NULL DEFAULT 0,
		version     INTEGER NOT NULL DEFAULT 0,
		tried       INTEGER NOT NULL DEFAULT 0,
		problem     TEXT    NOT NULL DEFAULT '',
		created_at  INTEGER NOT NULL
	);
	CREATE TABLE IF NOT EXISTS cache (
		name  TEXT PRIMARY KEY,
		value TEXT NOT NULL
	);
`

// OpKind is what an Op does in ActaTempus.
type OpKind string

// The kinds. Start and End are Unix milliseconds.
const (
	OpEntry    OpKind = "entry"     // books Start to End
	OpStart    OpKind = "start"     // starts the timer at Start
	OpStop     OpKind = "stop"      // stops the timer that runs since Start at End
	OpText     OpKind = "text"      // describes the timer that runs since Start
	OpClockIn  OpKind = "clock_in"  // stamps in at Start
	OpClockOut OpKind = "clock_out" // stamps out at Start
)

// Op is something done here that ActaTempus does not know yet.
type Op struct {
	ID          int64  `json:"id"`
	RequestID   string `json:"-"`
	Kind        OpKind `json:"kind"`
	Start       int64  `json:"start"`
	End         int64  `json:"end"`
	ProjectID   string `json:"projectId"`
	Project     string `json:"project"`
	ActivityID  string `json:"activityId"`
	Activity    string `json:"activity"`
	Description string `json:"description"`
	// Pictures: the kept pictures of the time go to the entry as well.
	Pictures bool `json:"pictures"`
	// Version of the timer in the last attempt.
	Version int64 `json:"-"`
	// Tried: it was sent once, and whether it arrived is not known.
	Tried bool `json:"-"`
	// Problem is why ActaTempus refused it; the person has to decide.
	Problem string `json:"problem"`
}

const selectOp = `SELECT id, request_id, kind, started_at, ended_at, project_id, project, activity_id,
	activity, description, pictures, version, tried, problem FROM outbox `

func scanOp(row interface{ Scan(...any) error }) (o Op, err error) {
	err = row.Scan(&o.ID, &o.RequestID, &o.Kind, &o.Start, &o.End, &o.ProjectID, &o.Project, &o.ActivityID,
		&o.Activity, &o.Description, &o.Pictures, &o.Version, &o.Tried, &o.Problem)
	return
}

// AddOp puts an op at the end and returns its id.
func AddOp(o Op) (int64, error) {
	res, err := conn.Exec(`INSERT INTO outbox (request_id, kind, started_at, ended_at, project_id, project,
		activity_id, activity, description, pictures, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		o.RequestID, o.Kind, o.Start, o.End, o.ProjectID, o.Project, o.ActivityID, o.Activity, o.Description,
		o.Pictures, time.Now().UnixMilli())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// Ops lists everything that waits, in order.
func Ops() ([]Op, error) {
	rows, err := conn.Query(selectOp + `ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Op{}
	for rows.Next() {
		o, err := scanOp(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// GetOp returns false when the op is gone.
func GetOp(id int64) (Op, bool, error) { return oneOp(`WHERE id = ?`, id) }

func oneOp(where string, arg any) (Op, bool, error) {
	o, err := scanOp(conn.QueryRow(selectOp+where, arg))
	if errors.Is(err, sql.ErrNoRows) {
		return Op{}, false, nil
	}
	return o, err == nil, err
}

// UpdateOp writes everything but the place in the order.
func UpdateOp(o Op) error {
	_, err := conn.Exec(`UPDATE outbox SET request_id = ?, kind = ?, started_at = ?, ended_at = ?, project_id = ?,
		project = ?, activity_id = ?, activity = ?, description = ?, pictures = ?, version = ?, tried = ?, problem = ? WHERE id = ?`,
		o.RequestID, o.Kind, o.Start, o.End, o.ProjectID, o.Project, o.ActivityID, o.Activity,
		o.Description, o.Pictures, o.Version, o.Tried, o.Problem, o.ID)
	return err
}

// DeleteOp forgets an op.
func DeleteOp(id int64) error {
	_, err := conn.Exec(`DELETE FROM outbox WHERE id = ?`, id)
	return err
}

// Remember keeps a value under a name.
func Remember(name string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = conn.Exec(`INSERT OR REPLACE INTO cache (name, value) VALUES (?, ?)`, name, string(data))
	return err
}

// Recall reads a value into out. It returns false when there is none.
func Recall(name string, out any) (bool, error) {
	var data string
	err := conn.QueryRow(`SELECT value FROM cache WHERE name = ?`, name).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// A value of an older version that no longer fits is no value.
	return json.Unmarshal([]byte(data), out) == nil, nil
}

// Forget drops everything whose name begins with prefix.
func Forget(prefix string) error {
	_, err := conn.Exec(`DELETE FROM cache WHERE substr(name, 1, ?) = ?`, len(prefix), prefix)
	return err
}

// ForgetBefore drops the names from prefix up to name.
func ForgetBefore(prefix, name string) error {
	_, err := conn.Exec(`DELETE FROM cache WHERE name >= ? AND name < ?`, prefix, name)
	return err
}

// EntryOfRequest returns the entry that a request booked, or "".
func EntryOfRequest(requestID string) (string, error) {
	var id string
	err := conn.QueryRow(`SELECT entry_id FROM bookings WHERE request_id = ?`, requestID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}
