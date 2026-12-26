package db

import (
	"database/sql"
	"errors"
	"time"
)

// pins: pictures, or cutouts of them, that belong to the result of a stretch
// of work. They go to ActaTempus with its entry. A pin ends with its picture.
const pinsSchema = `
	CREATE TABLE IF NOT EXISTS pins (
		id       INTEGER PRIMARY KEY,
		shot_id  INTEGER NOT NULL,
		x        INTEGER NOT NULL DEFAULT 0,
		y        INTEGER NOT NULL DEFAULT 0,
		w        INTEGER NOT NULL DEFAULT 0,
		h        INTEGER NOT NULL DEFAULT 0,
		entry_id TEXT    NOT NULL DEFAULT ''
	);
	CREATE INDEX IF NOT EXISTS idx_pins_shot ON pins(shot_id);
	CREATE TRIGGER IF NOT EXISTS pins_end AFTER DELETE ON screenshots
	BEGIN DELETE FROM pins WHERE shot_id = OLD.id; END;
`

// Pin is a picture to keep with an entry. W and H 0 mean the whole picture.
type Pin struct {
	ID      int64  `json:"id"`
	ShotID  int64  `json:"shotId"`
	At      int64  `json:"at"` // when the picture was taken, Unix milliseconds
	X       int    `json:"x"`
	Y       int    `json:"y"`
	W       int    `json:"w"`
	H       int    `json:"h"`
	EntryID string `json:"entryId"` // "" until it is in ActaTempus
}

const selectPin = `SELECT p.id, p.shot_id, s.captured_at, p.x, p.y, p.w, p.h, p.entry_id
	FROM pins p JOIN screenshots s ON s.id = p.shot_id `

func scanPin(row interface{ Scan(...any) error }) (p Pin, err error) {
	err = row.Scan(&p.ID, &p.ShotID, &p.At, &p.X, &p.Y, &p.W, &p.H, &p.EntryID)
	return
}

// AddPin keeps a picture. It returns false when the picture is gone.
func AddPin(p Pin) (bool, error) {
	res, err := conn.Exec(`INSERT INTO pins (shot_id, x, y, w, h)
		SELECT id, ?, ?, ?, ? FROM screenshots WHERE id = ?`, p.X, p.Y, p.W, p.H, p.ShotID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// PinsBetween lists the pins of pictures taken in [from, to).
func PinsBetween(from, to time.Time) ([]Pin, error) {
	rows, err := conn.Query(selectPin+`WHERE s.captured_at >= ? AND s.captured_at < ? ORDER BY s.captured_at, p.id`,
		from.UnixMilli(), to.UnixMilli())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Pin{}
	for rows.Next() {
		p, err := scanPin(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetPin returns a pin; false when there is none.
func GetPin(id int64) (Pin, bool, error) {
	p, err := scanPin(conn.QueryRow(selectPin+`WHERE p.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Pin{}, false, nil
	}
	return p, err == nil, err
}

// PinUploaded says which entry has the pin's picture.
func PinUploaded(id int64, entryID string) error {
	_, err := conn.Exec(`UPDATE pins SET entry_id = ? WHERE id = ?`, entryID, id)
	return err
}

// FreePins makes the pins of an entry that was taken back ready for the next.
func FreePins(entryID string) error {
	_, err := conn.Exec(`UPDATE pins SET entry_id = '' WHERE entry_id = ?`, entryID)
	return err
}

// DeletePin forgets a pin; its picture stays.
func DeletePin(id int64) error {
	_, err := conn.Exec(`DELETE FROM pins WHERE id = ?`, id)
	return err
}
