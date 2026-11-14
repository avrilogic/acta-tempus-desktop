package db

import (
	"database/sql"
	"os"
	"path/filepath"
	"time"

	"screen-dvr/internal/eventlog"

	_ "modernc.org/sqlite"
)

var conn *sql.DB

// Screenshot ist eine Zeile aus der screenshots-Tabelle (ohne BLOB).
type Screenshot struct {
	ID           int64
	SessionName  string
	CapturedAt   time.Time
	WindowTitle  string
	ProcessName  string
	MonitorCount int
	Width        int
	Height       int
}

func Open(outputDir string) error {
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return err
	}
	var err error
	conn, err = sql.Open("sqlite", filepath.Join(outputDir, "recorder.db"))
	if err != nil {
		return err
	}
	conn.SetMaxOpenConns(1)
	if _, err = conn.Exec(`PRAGMA journal_mode=WAL; PRAGMA synchronous=NORMAL;`); err != nil {
		return err
	}
	return initSchema()
}

func Close() {
	if conn != nil {
		conn.Close()
	}
}

func initSchema() error {
	_, err := conn.Exec(`
		CREATE TABLE IF NOT EXISTS sessions (
			id         INTEGER PRIMARY KEY,
			name       TEXT    NOT NULL UNIQUE,
			started_at INTEGER NOT NULL
		);
		CREATE TABLE IF NOT EXISTS screenshots (
			id            INTEGER PRIMARY KEY,
			session_id    INTEGER NOT NULL REFERENCES sessions(id),
			captured_at   INTEGER NOT NULL,
			window_title  TEXT    NOT NULL DEFAULT '',
			process_name  TEXT    NOT NULL DEFAULT '',
			monitor_count INTEGER NOT NULL DEFAULT 1,
			width         INTEGER NOT NULL DEFAULT 0,
			height        INTEGER NOT NULL DEFAULT 0,
			jpeg_data     BLOB    NOT NULL
		);
		CREATE INDEX IF NOT EXISTS idx_ss_time ON screenshots(captured_at);
	`)
	return err
}

func NewSession(name string) (int64, error) {
	res, err := conn.Exec(
		`INSERT INTO sessions (name, started_at) VALUES (?, ?)`,
		name, time.Now().Unix(),
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func Insert(sessionID int64, capturedAt time.Time, windowTitle, processName string, monitorCount, w, h int, jpegData []byte) error {
	_, err := conn.Exec(`
		INSERT INTO screenshots
			(session_id, captured_at, window_title, process_name, monitor_count, width, height, jpeg_data)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		sessionID, capturedAt.UnixMilli(),
		windowTitle, processName,
		monitorCount, w, h,
		jpegData,
	)
	return err
}

func List() ([]Screenshot, error) {
	rows, err := conn.Query(`
		SELECT s.id, ss.name, s.captured_at,
		       s.window_title, s.process_name,
		       s.monitor_count, s.width, s.height
		FROM screenshots s
		JOIN sessions ss ON s.session_id = ss.id
		ORDER BY s.captured_at
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []Screenshot
	for rows.Next() {
		var r Screenshot
		var ms int64
		if err := rows.Scan(&r.ID, &r.SessionName, &ms,
			&r.WindowTitle, &r.ProcessName,
			&r.MonitorCount, &r.Width, &r.Height); err != nil {
			return nil, err
		}
		r.CapturedAt = time.UnixMilli(ms)
		list = append(list, r)
	}
	return list, rows.Err()
}

func LoadJPEG(id int64) ([]byte, error) {
	var data []byte
	err := conn.QueryRow(`SELECT jpeg_data FROM screenshots WHERE id = ?`, id).Scan(&data)
	return data, err
}

// ListFiltered returns screenshots matching query (window_title or process_name LIKE).
func ListFiltered(query string) ([]Screenshot, error) {
	if query == "" {
		return List()
	}
	q := "%" + query + "%"
	rows, err := conn.Query(`
		SELECT s.id, ss.name, s.captured_at,
		       s.window_title, s.process_name,
		       s.monitor_count, s.width, s.height
		FROM screenshots s
		JOIN sessions ss ON s.session_id = ss.id
		WHERE s.window_title LIKE ? OR s.process_name LIKE ?
		ORDER BY s.captured_at
	`, q, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Screenshot
	for rows.Next() {
		var r Screenshot
		var ms int64
		if err := rows.Scan(&r.ID, &r.SessionName, &ms,
			&r.WindowTitle, &r.ProcessName,
			&r.MonitorCount, &r.Width, &r.Height); err != nil {
			return nil, err
		}
		r.CapturedAt = time.UnixMilli(ms)
		list = append(list, r)
	}
	return list, rows.Err()
}

// ProcessStat holds aggregated screenshot count per process.
type ProcessStat struct {
	ProcessName string
	Count       int
}

// ProcessStats returns screenshot counts grouped by process for the given period.
func ProcessStats(since time.Time) ([]ProcessStat, error) {
	rows, err := conn.Query(`
		SELECT process_name, COUNT(*) as cnt
		FROM screenshots
		WHERE captured_at > ?
		GROUP BY process_name
		ORDER BY cnt DESC
		LIMIT 30
	`, since.UnixMilli())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var results []ProcessStat
	for rows.Next() {
		var s ProcessStat
		rows.Scan(&s.ProcessName, &s.Count)
		results = append(results, s)
	}
	return results, rows.Err()
}

// Stats returns total screenshot count and sum of JPEG sizes in bytes.
func Stats() (count int64, sizeBytes int64, err error) {
	err = conn.QueryRow(
		`SELECT COUNT(*), COALESCE(SUM(LENGTH(jpeg_data)), 0) FROM screenshots`,
	).Scan(&count, &sizeBytes)
	return
}

// Cleanup deletes screenshots older than retentionDays. Freigewordener
// Platz wird von SQLite wiederverwendet; komprimiert wird nur bei Bedarf
// (siehe MaybeVacuum).
func Cleanup(retentionDays int) (int64, error) {
	cutoff := time.Now().AddDate(0, 0, -retentionDays).UnixMilli()
	res, err := conn.Exec(`DELETE FROM screenshots WHERE captured_at < ?`, cutoff)
	if err != nil {
		return 0, err
	}
	deleted, _ := res.RowsAffected()
	if deleted > 0 {
		conn.Exec(`DELETE FROM sessions WHERE id NOT IN (SELECT DISTINCT session_id FROM screenshots)`)
		eventlog.Add("Retention: %d Screenshots geloescht (aelter als %d Tage)", deleted, retentionDays)
		MaybeVacuum()
	}
	return deleted, nil
}

// MaybeVacuum kompaktiert die Datenbank nur, wenn mindestens 20% der Datei
// (und mindestens 64 MB) aus freien Seiten bestehen. VACUUM schreibt die
// komplette Datei neu und blockiert dabei alle anderen DB-Zugriffe - bei
// vielen GB dauert das Minuten, daher nicht nach jedem Loeschen.
func MaybeVacuum() {
	var pageCount, freeCount, pageSize int64
	if conn.QueryRow(`PRAGMA page_count`).Scan(&pageCount) != nil ||
		conn.QueryRow(`PRAGMA freelist_count`).Scan(&freeCount) != nil ||
		conn.QueryRow(`PRAGMA page_size`).Scan(&pageSize) != nil {
		return
	}
	freeBytes := freeCount * pageSize
	if pageCount == 0 || freeBytes < 64*1024*1024 || freeCount*5 < pageCount {
		return
	}
	eventlog.Add("Vacuum: %d%% der Datenbank frei, komprimiere...", freeCount*100/pageCount)
	Vacuum()
}

// CountRange returns the count and total JPEG byte size of screenshots
// captured within [fromMs, toMs] (inclusive).
func CountRange(fromMs, toMs int64) (count int64, sizeBytes int64, err error) {
	err = conn.QueryRow(
		`SELECT COUNT(*), COALESCE(SUM(LENGTH(jpeg_data)), 0)
		 FROM screenshots WHERE captured_at >= ? AND captured_at <= ?`,
		fromMs, toMs,
	).Scan(&count, &sizeBytes)
	return
}

// DeleteRange deletes screenshots captured within [fromMs, toMs] (inclusive)
// and removes any sessions left without screenshots. Kompaktiert wird nur bei
// Bedarf (MaybeVacuum); der Button "Datenbank komprimieren" erzwingt es.
func DeleteRange(fromMs, toMs int64) (int64, error) {
	res, err := conn.Exec(
		`DELETE FROM screenshots WHERE captured_at >= ? AND captured_at <= ?`,
		fromMs, toMs,
	)
	if err != nil {
		return 0, err
	}
	deleted, _ := res.RowsAffected()
	if deleted > 0 {
		conn.Exec(`DELETE FROM sessions WHERE id NOT IN (SELECT DISTINCT session_id FROM screenshots)`)
		MaybeVacuum()
		eventlog.Add("Manuell geloescht: %d Screenshots im gewaehlten Bereich", deleted)
	}
	return deleted, nil
}

// Vacuum compacts the database file to reclaim free space.
func Vacuum() error {
	_, err := conn.Exec(`VACUUM`)
	if err == nil {
		eventlog.Add("Datenbank komprimiert (VACUUM)")
	}
	return err
}
