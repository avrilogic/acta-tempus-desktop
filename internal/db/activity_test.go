package db

import (
	"testing"
	"time"

	"screen-dvr/internal/blocks"
	"screen-dvr/internal/tracker"
)

func open(t *testing.T) {
	t.Helper()
	if err := Open(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(Close)
}

func shot(t *testing.T, session int64, at time.Time, process, title string) {
	t.Helper()
	if err := Insert(session, at, title, process, 1, 10, 10, []byte("jpeg")); err != nil {
		t.Fatal(err)
	}
}

func TestBackfillEstimatesOnce(t *testing.T) {
	open(t)
	s, _ := NewSession("s")
	t0 := time.Date(2026, 11, 13, 20, 0, 0, 0, time.Local)
	shot(t, s, t0, "Code.exe", "a")
	shot(t, s, t0.Add(4*time.Minute), "Code.exe", "a")
	shot(t, s, t0.Add(5*time.Minute), "brave.exe", "b")
	shot(t, s, t0.Add(6*time.Minute), "brave.exe", "b")
	shot(t, s, t0.Add(60*time.Minute), "brave.exe", "b")
	shot(t, s, t0.Add(61*time.Minute), "brave.exe", "b")
	n, err := Backfill(5 * time.Minute)
	if err != nil || n != 3 {
		t.Fatalf("n = %d, err = %v", n, err)
	}
	segs, err := ActivityBetween(t0, t0.Add(2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	var total time.Duration
	for _, s := range segs {
		total += s.End.Sub(s.Start)
	}
	if total != 7*time.Minute || segs[0].End.Sub(segs[0].Start) != 5*time.Minute {
		t.Errorf("total %v, segments %v", total, segs)
	}
	if n, err := Backfill(5 * time.Minute); err != nil || n != 0 {
		t.Errorf("second run: n = %d, err = %v", n, err)
	}
}

func TestTrimOnlyTouchesTheEnd(t *testing.T) {
	open(t)
	t0 := time.Date(2026, 12, 25, 9, 0, 0, 0, time.Local)
	var a Activity
	for i := range 3 {
		id, err := a.Begin(t0.Add(time.Duration(i)*10*time.Minute), tracker.Sample{Process: "p"})
		if err != nil {
			t.Fatal(err)
		}
		if err := a.Extend(id, t0.Add(time.Duration(i+1)*10*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.Trim(t0.Add(15 * time.Minute)); err != nil {
		t.Fatal(err)
	}
	segs, _ := ActivityBetween(t0, t0.Add(time.Hour))
	if len(segs) != 2 || !segs[0].End.Equal(t0.Add(10*time.Minute)) || !segs[1].End.Equal(t0.Add(15*time.Minute)) {
		t.Errorf("segments %v", segs)
	}
}

func TestDaysAndSearch(t *testing.T) {
	open(t)
	s, _ := NewSession("s")
	shot(t, s, time.Date(2026, 11, 13, 23, 59, 59, 0, time.Local), "Code.exe", "100% fertig")
	shot(t, s, time.Date(2026, 11, 14, 0, 0, 0, 0, time.Local), "brave.exe", "Seite")
	shot(t, s, time.Date(2026, 11, 14, 12, 0, 0, 0, time.Local), "brave.exe", "1000 Dinge")
	for q, want := range map[string][]DayCount{
		"":      {{"2026-11-13", 1}, {"2026-11-14", 2}},
		"brave": {{"2026-11-14", 2}},
		"100%":  {{"2026-11-13", 1}},
	} {
		got, err := Days(q)
		if err != nil || len(got) != len(want) {
			t.Fatalf("Days(%q) = %v, %v", q, got, err)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("Days(%q) = %v, want %v", q, got, want)
			}
		}
	}
	from, to, _ := DayRange("2026-11-14")
	if shots, err := ShotsBetween(from, to, "seite"); err != nil || len(shots) != 1 {
		t.Errorf("shots %v, %v", shots, err)
	}
}

func TestRulesOfAnOlderVersion(t *testing.T) {
	dir := t.TempDir()
	if err := Open(dir); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		`DROP TABLE rules`,
		`CREATE TABLE rules (id INTEGER PRIMARY KEY, field TEXT NOT NULL, pattern TEXT NOT NULL, project_id TEXT NOT NULL,
			project TEXT NOT NULL DEFAULT '', activity_id TEXT NOT NULL DEFAULT '', description TEXT NOT NULL DEFAULT '',
			UNIQUE (field, pattern))`,
		`INSERT INTO rules (field, pattern, project_id) VALUES ('title', 'dvr', 'p1'), ('title', 'web', 'p2')`,
	} {
		if _, err := conn.Exec(sql); err != nil {
			t.Fatal(err)
		}
	}
	Close()
	// Twice: the columns come once.
	for range 2 {
		if err := Open(dir); err != nil {
			t.Fatal(err)
		}
		Close()
	}
	if err := Open(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(Close)
	rules, err := Rules()
	if err != nil || len(rules) != 2 || rules[0].ProjectID != "p1" || rules[0].Private || rules[0].First {
		t.Fatalf("%+v, %v", rules, err)
	}

	r := rules[0]
	r.Unless, r.First, r.Pattern = "alt", true, "desktop"
	if err := ChangeRule(r); err != nil {
		t.Fatal(err)
	}
	if rules, _ = Rules(); rules[0] != r {
		t.Errorf("%+v", rules)
	}
	if r.Pattern = "web"; ChangeRule(r) != ErrRuleTaken {
		t.Error("two rules for one text")
	}
}

func TestRulesAndBookings(t *testing.T) {
	open(t)
	for _, p := range []string{"p1", "p2"} {
		if err := SaveRule(blocks.Rule{Field: "title", Pattern: "dvr", ProjectID: p}); err != nil {
			t.Fatal(err)
		}
	}
	rules, err := Rules()
	if err != nil || len(rules) != 1 || rules[0].ProjectID != "p2" {
		t.Fatalf("rules %v, %v", rules, err)
	}
	if err := SaveBooking(Booking{RequestID: "r", Start: 1000, End: 2000, EntryID: "e", OperationID: "op"}); err != nil {
		t.Fatal(err)
	}
	if op, err := BookingOperation("e"); err != nil || op != "op" {
		t.Errorf("operation %q, %v", op, err)
	}
	if op, err := BookingOperation("x"); err != nil || op != "" {
		t.Errorf("unknown entry: %q, %v", op, err)
	}
	if b, err := BookingsBetween(time.UnixMilli(1500), time.UnixMilli(3000)); err != nil || len(b) != 1 {
		t.Errorf("bookings %v, %v", b, err)
	}
}
