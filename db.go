package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

var recDB *sql.DB

// DBScreenshot ist eine Zeile aus der screenshots-Tabelle (ohne BLOB).
type DBScreenshot struct {
	ID           int64
	SessionName  string
	CapturedAt   time.Time
	WindowTitle  string
	ProcessName  string
	MonitorCount int
	Width        int
	Height       int
}

func openDB(outputDir string) error {
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return err
	}
	var err error
	recDB, err = sql.Open("sqlite", filepath.Join(outputDir, "recorder.db"))
	if err != nil {
		return err
	}
	recDB.SetMaxOpenConns(1)
	if _, err = recDB.Exec(`PRAGMA journal_mode=WAL; PRAGMA synchronous=NORMAL;`); err != nil {
		return err
	}
	return dbInitSchema()
}

func closeDB() {
	if recDB != nil {
		recDB.Close()
	}
}

func dbInitSchema() error {
	_, err := recDB.Exec(`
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

func dbNewSession(name string) (int64, error) {
	res, err := recDB.Exec(
		`INSERT INTO sessions (name, started_at) VALUES (?, ?)`,
		name, time.Now().Unix(),
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func dbInsert(sessionID int64, capturedAt time.Time, windowTitle, processName string, monitorCount, w, h int, jpegData []byte) error {
	_, err := recDB.Exec(`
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

func dbList() ([]DBScreenshot, error) {
	rows, err := recDB.Query(`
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

	var list []DBScreenshot
	for rows.Next() {
		var r DBScreenshot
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

func dbLoadJPEG(id int64) ([]byte, error) {
	var data []byte
	err := recDB.QueryRow(`SELECT jpeg_data FROM screenshots WHERE id = ?`, id).Scan(&data)
	return data, err
}

// dbListFiltered returns screenshots matching query (window_title or process_name LIKE).
func dbListFiltered(query string) ([]DBScreenshot, error) {
	if query == "" {
		return dbList()
	}
	q := "%" + query + "%"
	rows, err := recDB.Query(`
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
	var list []DBScreenshot
	for rows.Next() {
		var r DBScreenshot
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

// dbProcessStats returns screenshot counts grouped by process for the given period.
func dbProcessStats(since time.Time) ([]ProcessStat, error) {
	rows, err := recDB.Query(`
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

// dbStats returns total screenshot count and sum of JPEG sizes in bytes.
func dbStats() (count int64, sizeBytes int64, err error) {
	err = recDB.QueryRow(
		`SELECT COUNT(*), COALESCE(SUM(LENGTH(jpeg_data)), 0) FROM screenshots`,
	).Scan(&count, &sizeBytes)
	return
}

// dbCleanup deletes screenshots older than retentionDays. Freigewordener
// Platz wird von SQLite wiederverwendet; komprimiert wird nur bei Bedarf
// (siehe dbMaybeVacuum).
func dbCleanup(retentionDays int) (int64, error) {
	cutoff := time.Now().AddDate(0, 0, -retentionDays).UnixMilli()
	res, err := recDB.Exec(`DELETE FROM screenshots WHERE captured_at < ?`, cutoff)
	if err != nil {
		return 0, err
	}
	deleted, _ := res.RowsAffected()
	if deleted > 0 {
		recDB.Exec(`DELETE FROM sessions WHERE id NOT IN (SELECT DISTINCT session_id FROM screenshots)`)
		logAdd("Retention: %d Screenshots geloescht (aelter als %d Tage)", deleted, retentionDays)
		dbMaybeVacuum()
	}
	return deleted, nil
}

// dbMaybeVacuum kompaktiert die Datenbank nur, wenn mindestens 20% der Datei
// (und mindestens 64 MB) aus freien Seiten bestehen. VACUUM schreibt die
// komplette Datei neu und blockiert dabei alle anderen DB-Zugriffe - bei
// vielen GB dauert das Minuten, daher nicht nach jedem Loeschen.
func dbMaybeVacuum() {
	var pageCount, freeCount, pageSize int64
	if recDB.QueryRow(`PRAGMA page_count`).Scan(&pageCount) != nil ||
		recDB.QueryRow(`PRAGMA freelist_count`).Scan(&freeCount) != nil ||
		recDB.QueryRow(`PRAGMA page_size`).Scan(&pageSize) != nil {
		return
	}
	freeBytes := freeCount * pageSize
	if pageCount == 0 || freeBytes < 64*1024*1024 || freeCount*5 < pageCount {
		return
	}
	logAdd("Vacuum: %d%% der Datenbank frei, komprimiere...", freeCount*100/pageCount)
	dbVacuum()
}

// dbCountRange returns the count and total JPEG byte size of screenshots
// captured within [fromMs, toMs] (inclusive).
func dbCountRange(fromMs, toMs int64) (count int64, sizeBytes int64, err error) {
	err = recDB.QueryRow(
		`SELECT COUNT(*), COALESCE(SUM(LENGTH(jpeg_data)), 0)
		 FROM screenshots WHERE captured_at >= ? AND captured_at <= ?`,
		fromMs, toMs,
	).Scan(&count, &sizeBytes)
	return
}

// dbDeleteRange deletes screenshots captured within [fromMs, toMs] (inclusive)
// and removes any sessions left without screenshots. Kompaktiert wird nur bei
// Bedarf (dbMaybeVacuum); der Button "Datenbank komprimieren" erzwingt es.
func dbDeleteRange(fromMs, toMs int64) (int64, error) {
	res, err := recDB.Exec(
		`DELETE FROM screenshots WHERE captured_at >= ? AND captured_at <= ?`,
		fromMs, toMs,
	)
	if err != nil {
		return 0, err
	}
	deleted, _ := res.RowsAffected()
	if deleted > 0 {
		recDB.Exec(`DELETE FROM sessions WHERE id NOT IN (SELECT DISTINCT session_id FROM screenshots)`)
		dbMaybeVacuum()
		logAdd("Manuell geloescht: %d Screenshots im gewaehlten Bereich", deleted)
	}
	return deleted, nil
}

// dbVacuum compacts the database file to reclaim free space.
func dbVacuum() error {
	_, err := recDB.Exec(`VACUUM`)
	if err == nil {
		logAdd("Datenbank komprimiert (VACUUM)")
	}
	return err
}
