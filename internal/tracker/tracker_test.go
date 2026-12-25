package tracker

import (
	"testing"
	"time"
)

type seg struct {
	start, end time.Time
	s          Sample
}

type memory struct{ segs []seg }

func (m *memory) Begin(start time.Time, s Sample) (int64, error) {
	m.segs = append(m.segs, seg{start, start, s})
	return int64(len(m.segs) - 1), nil
}

func (m *memory) Extend(id int64, end time.Time) error {
	m.segs[id].end = end
	return nil
}

func (m *memory) Trim(at time.Time) error {
	var kept []seg
	for _, s := range m.segs {
		if !s.start.Before(at) {
			continue
		}
		if s.end.After(at) {
			s.end = at
		}
		kept = append(kept, s)
	}
	m.segs = kept
	return nil
}

var t0 = time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)

func at(sec int) time.Time { return t0.Add(time.Duration(sec) * time.Second) }

func active(process, title string) State {
	return State{Sample: Sample{process, title}, Active: true, IdleLimit: 5 * time.Minute}
}

// want compares the segments as start, end, process in seconds after t0.
func want(t *testing.T, m *memory, rows ...[3]any) {
	t.Helper()
	if len(m.segs) != len(rows) {
		t.Fatalf("%d segments, want %d: %v", len(m.segs), len(rows), m.segs)
	}
	for i, r := range rows {
		s := m.segs[i]
		if !s.start.Equal(at(r[0].(int))) || !s.end.Equal(at(r[1].(int))) || s.s.Process != r[2].(string) {
			t.Errorf("segment %d = %v–%v %s, want %v", i, s.start.Sub(t0), s.end.Sub(t0), s.s.Process, r)
		}
	}
}

func TestSegmentsFollowTheWindow(t *testing.T) {
	m := &memory{}
	tr := New(m, nil)
	for s := 0; s < 20; s += 2 {
		tr.Step(at(s), active("Code.exe", "main.go"))
	}
	for s := 20; s <= 40; s += 2 {
		tr.Step(at(s), active("brave.exe", "Docs"))
	}
	tr.Stop(at(42))
	want(t, m, [3]any{0, 20, "Code.exe"}, [3]any{20, 40, "brave.exe"})
}

func TestIdleTakesTheTimeBack(t *testing.T) {
	m := &memory{}
	tr := New(m, nil)
	tr.Step(at(0), active("Code.exe", "main.go"))
	// Last input at 100 s. The title changes by itself at 200 s.
	for s := 2; s <= 400; s += 2 {
		st := active("Code.exe", "main.go")
		if s >= 200 {
			st.Title = "other.go"
		}
		if s > 100 {
			st.Idle = time.Duration(s-100) * time.Second
		}
		tr.Step(at(s), st)
	}
	want(t, m, [3]any{0, 100, "Code.exe"})
	// Staying idle does not trim again.
	tr.Step(at(402), State{Sample: Sample{"Code.exe", "x"}, Active: true, Idle: 302 * time.Second, IdleLimit: 5 * time.Minute})
	want(t, m, [3]any{0, 100, "Code.exe"})
}

func TestSleepAndPauseEndASegment(t *testing.T) {
	m := &memory{}
	tr := New(m, nil)
	tr.Step(at(0), active("Code.exe", "a"))
	tr.Step(at(2), active("Code.exe", "a"))
	tr.Step(at(3600), active("Code.exe", "a")) // woke up
	tr.Step(at(3602), active("Code.exe", "a"))
	paused := active("Code.exe", "a")
	paused.Active = false
	tr.Step(at(3604), paused)
	tr.Step(at(3700), active("LockApp.exe", "Windows-Sperrbildschirm"))
	want(t, m, [3]any{0, 2, "Code.exe"}, [3]any{3600, 3602, "Code.exe"})
}

func TestCleanTitle(t *testing.T) {
	for in, want := range map[string]string{
		"⠋ Fix the build":            "Fix the build",
		"✳ Fix the build":            "Fix the build",
		"(3) Posteingang – Mail":     "Posteingang – Mail",
		"(99+) Chat":                 "Chat",
		"(Entwurf) Angebot":          "(Entwurf) Angebot",
		"● main.go - screen-dvr":     "main.go - screen-dvr",
		"✳":                          "✳",
		"":                           "",
		"main.go - screen-dvr - X":   "main.go - screen-dvr - X",
		"* notes.txt - Editor":       "notes.txt - Editor",
		"2026 Planung.xlsx - Excel ": "2026 Planung.xlsx - Excel",
	} {
		if got := CleanTitle(in); got != want {
			t.Errorf("CleanTitle(%q) = %q, want %q", in, got, want)
		}
	}
}
