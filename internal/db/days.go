package db

import (
	"strings"
	"time"
)

// DayLayout is how a local day is written everywhere: 2026-12-25.
const DayLayout = "2006-01-02"

// DayRange returns the first instant of a local day and of the next one.
func DayRange(day string) (from, to time.Time, err error) {
	from, err = time.ParseInLocation(DayLayout, day, time.Local)
	if err != nil {
		return
	}
	return from, from.AddDate(0, 0, 1), nil
}

// DayCount is a day with recordings.
type DayCount struct {
	Day   string `json:"day"`
	Count int    `json:"count"`
}

// Days lists the days with screenshots, oldest first; query filters by window
// title and program.
func Days(query string) ([]DayCount, error) {
	if query == "" {
		return allDays()
	}
	q := like(query)
	rows, err := conn.Query(`
		SELECT captured_at FROM screenshots
		WHERE window_title LIKE ? ESCAPE '\' OR process_name LIKE ? ESCAPE '\'
		ORDER BY captured_at`, q, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DayCount{}
	for rows.Next() {
		var ms int64
		if err := rows.Scan(&ms); err != nil {
			return nil, err
		}
		day := time.UnixMilli(ms).Format(DayLayout)
		if n := len(out); n > 0 && out[n-1].Day == day {
			out[n-1].Count++
		} else {
			out = append(out, DayCount{day, 1})
		}
	}
	return out, rows.Err()
}

// allDays hops from day to day over the time index instead of reading every
// row.
func allDays() ([]DayCount, error) {
	out := []DayCount{}
	next := int64(0)
	for {
		var ms *int64
		if err := conn.QueryRow(`SELECT MIN(captured_at) FROM screenshots WHERE captured_at >= ?`, next).Scan(&ms); err != nil {
			return nil, err
		}
		if ms == nil {
			return out, nil
		}
		day := time.UnixMilli(*ms).Format(DayLayout)
		from, to, err := DayRange(day)
		if err != nil {
			return nil, err
		}
		var n int
		if err := conn.QueryRow(`SELECT COUNT(*) FROM screenshots WHERE captured_at >= ? AND captured_at < ?`,
			from.UnixMilli(), to.UnixMilli()).Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, DayCount{day, n})
		next = to.UnixMilli()
	}
}

// Shot is one screenshot without its image.
type Shot struct {
	ID      int64  `json:"id"`
	At      int64  `json:"at"` // Unix milliseconds
	Title   string `json:"title"`
	Process string `json:"process"`
}

// ShotsBetween lists screenshots from (inclusive) to (exclusive) by time.
func ShotsBetween(from, to time.Time, query string) ([]Shot, error) {
	q := like(query)
	rows, err := conn.Query(`
		SELECT id, captured_at, window_title, process_name FROM screenshots
		WHERE captured_at >= ? AND captured_at < ?
		  AND (window_title LIKE ? ESCAPE '\' OR process_name LIKE ? ESCAPE '\')
		ORDER BY captured_at, id`, from.UnixMilli(), to.UnixMilli(), q, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Shot{}
	for rows.Next() {
		var s Shot
		if err := rows.Scan(&s.ID, &s.At, &s.Title, &s.Process); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// like turns what a person typed into a pattern in which % and _ are letters.
func like(query string) string {
	return "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(query) + "%"
}
