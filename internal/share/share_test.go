package share

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"screen-dvr/internal/acta"
	"screen-dvr/internal/acta/actatest"
	"screen-dvr/internal/blocks"
	"screen-dvr/internal/config"
	"screen-dvr/internal/db"
	"screen-dvr/internal/eventlog"
	"screen-dvr/internal/state"
	"screen-dvr/internal/tracker"
)

type fixture struct {
	*Service
	t    *testing.T
	acta *actatest.Server
	off  bool // guarded by the lock of acta
	stop context.CancelFunc
	over chan struct{} // Run has returned
}

func setup(t *testing.T) *fixture {
	t.Helper()
	if err := db.Open(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	state.SetConfig(config.Default())
	eventlog.Clear()
	f := &fixture{t: t, acta: &actatest.Server{}, over: make(chan struct{})}
	srv := httptest.NewServer(f.acta)
	t.Cleanup(srv.Close)
	f.Service = New(func() (*acta.Client, error) {
		var off bool
		f.acta.Set(func(*actatest.Server) { off = f.off })
		if off {
			return nil, ErrOff
		}
		return acta.New(srv.URL, actatest.Key, "test")
	})
	f.first, f.longest = 5*time.Millisecond, 20*time.Millisecond
	return f
}

// run starts the loop; it ends with the test.
func (f *fixture) run() {
	ctx, cancel := context.WithCancel(context.Background())
	f.stop = cancel
	go func() { defer close(f.over); f.Run(ctx) }()
	f.t.Cleanup(func() { cancel(); <-f.over })
}

func (f *fixture) allow(on bool) {
	f.acta.Set(func(*actatest.Server) { f.off = !on })
	f.Changed()
}

func (f *fixture) waits() (n int) {
	f.acta.Set(func(s *actatest.Server) { n = s.Waits })
	return n
}

func (f *fixture) state() State {
	f.t.Helper()
	st, err := f.State()
	if err != nil {
		f.t.Fatal(err)
	}
	return st
}

func (f *fixture) eventually(what string, is func() bool) {
	f.t.Helper()
	for range 300 {
		if is() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	f.t.Fatalf("not so: %s", what)
}

// ask returns the answer, also as it came; ok is false when none came in time.
func (f *fixture) ask(day string, patience time.Duration) (a acta.DayAnswer, raw string, ok bool) {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), patience)
	defer cancel()
	data, err := f.acta.Ask(ctx, day, "Claude\n(Laptop)")
	if err != nil {
		return a, "", false
	}
	if err := json.Unmarshal(data, &a); err != nil {
		f.t.Fatal(err)
	}
	return a, string(data), true
}

// work records a window on 2026-12-01.
func (f *fixture) work(from, to, process, title string) {
	f.t.Helper()
	at := func(clock string) time.Time {
		v, err := time.ParseInLocation("2006-01-02 15:04", "2026-12-01 "+clock, time.Local)
		if err != nil {
			f.t.Fatal(err)
		}
		return v
	}
	id, err := db.Activity{}.Begin(at(from), tracker.Sample{Process: process, Title: title})
	if err == nil {
		err = db.Activity{}.Extend(id, at(to))
	}
	if err != nil {
		f.t.Fatal(err)
	}
}

func protocol() (lines []string) {
	for _, e := range eventlog.Entries() {
		lines = append(lines, e.Msg)
	}
	return lines
}

func TestAnAgentGetsTheDay(t *testing.T) {
	f := setup(t)
	f.work("09:00", "10:00", "Code.exe", "a.go - acta-tempus - Visual Studio Code")
	f.work("12:00", "12:30", "Code.exe", "b.go - website - Visual Studio Code")
	if err := db.SaveRule(blocks.Rule{Field: "title", Pattern: "website", ProjectID: "p_web", Project: "Website", Description: "Startseite"}); err != nil {
		t.Fatal(err)
	}
	// What is booked is in the answer all the same: the agent knows that itself.
	start := time.Date(2026, 12, 1, 9, 0, 0, 0, time.Local)
	if err := db.SaveBooking(db.Booking{RequestID: "r", Start: start.UnixMilli(), End: start.Add(time.Hour).UnixMilli(), EntryID: "e"}); err != nil {
		t.Fatal(err)
	}
	f.run()
	a, raw, ok := f.ask("2026-12-01", 5*time.Second)
	if !ok || a.Error != "" || len(a.Blocks) != 2 {
		t.Fatalf("%v %s", ok, raw)
	}
	if b := a.Blocks[0]; !b.Start.Equal(start) || !b.End.Equal(start.Add(time.Hour)) || b.Minutes != 60 || b.Topic != "acta-tempus" ||
		b.ProjectID != "" || len(b.Windows) != 1 || b.Windows[0].Program != "VS Code" || b.Windows[0].Minutes != 60 {
		t.Errorf("%+v", b)
	}
	if b := a.Blocks[1]; b.ProjectID != "p_web" || b.Project != "Website" || b.Description != "Startseite" {
		t.Errorf("%+v", b)
	}
	if strings.Contains(raw, `"activityId"`) {
		t.Errorf("an empty field is in the answer: %s", raw)
	}

	f.eventually("it is known who read", func() bool { return f.state().Last != nil })
	if last := f.state().Last; last.By != "Claude (Laptop)" || last.Day != "2026-12-01" || last.At == 0 {
		t.Errorf("%+v", last)
	}
	f.ask("2026-12-01", 5*time.Second)
	f.ask("2026-12-02", 5*time.Second)
	want := "„Claude (Laptop)“ hat den 01.12.2026 gelesen|„Claude (Laptop)“ hat nach dem 02.12.2026 gefragt, da ist nichts aufgezeichnet"
	f.eventually("one line for each day", func() bool { return strings.Join(protocol(), "|") == want })
}

func TestPrivateTimeStaysHere(t *testing.T) {
	f := setup(t)
	f.work("09:00", "10:00", "Code.exe", "a.go - acta-tempus - Visual Studio Code")
	f.work("10:00", "10:02", "chrome.exe", "Meine Bank - Google Chrome")
	f.work("10:02", "10:30", "Code.exe", "a.go - acta-tempus - Visual Studio Code")
	f.work("12:00", "12:30", "chrome.exe", "Meine Bank - Google Chrome")
	if err := db.SaveRule(blocks.Rule{Field: "title", Pattern: "bank", Private: true}); err != nil {
		t.Fatal(err)
	}
	f.run()
	a, raw, ok := f.ask("2026-12-01", 5*time.Second)
	if !ok || len(a.Blocks) != 1 || strings.Contains(raw, "Bank") || strings.Contains(raw, "Privat") {
		t.Errorf("%v %s", ok, raw)
	}
}

func TestADayWithoutTimes(t *testing.T) {
	f := setup(t)
	f.run()
	for day, want := range map[string]string{"2026-12-01": acta.DayEmpty, "yesterday": acta.DayFailed} {
		if a, raw, ok := f.ask(day, 5*time.Second); !ok || a.Error != want || strings.Contains(raw, "blocks") {
			t.Errorf("%s: %v %s", day, ok, raw)
		}
	}
	if f.state().Last != nil {
		t.Error("nobody got anything")
	}
}

func TestOffMeansNoRequest(t *testing.T) {
	f := setup(t)
	f.work("09:00", "10:00", "Code.exe", "a.go - x - Visual Studio Code")
	f.allow(false)
	f.run()
	if _, _, ok := f.ask("2026-12-01", 100*time.Millisecond); ok || f.waits() != 0 {
		t.Fatalf("answered: %v, %d requests", ok, f.waits())
	}
	f.allow(true)
	f.eventually("it asks", func() bool { return f.waits() == 1 })
	// Off again while the request is open: it ends at once.
	f.allow(false)
	if _, raw, ok := f.ask("2026-12-01", 100*time.Millisecond); ok || f.waits() != 1 {
		t.Errorf("answered %s, %d requests", raw, f.waits())
	}
	f.allow(true)
	f.eventually("it asks again", func() bool { return f.waits() == 2 })
	f.stop()
	select {
	case <-f.over:
	case <-time.After(time.Second):
		t.Error("the request outlives the program")
	}
}

func TestARefusedKeyStopsIt(t *testing.T) {
	f := setup(t)
	good := f.client
	f.client = func() (*acta.Client, error) {
		c, err := good()
		if err != nil {
			return nil, err
		}
		return acta.New(strings.TrimSuffix(c.Endpoint(), "/mcp"), "atk_old", "test")
	}
	f.run()
	f.eventually("it says so", func() bool { return f.state().Problem == acta.ErrKeyRefused.Error() })
	time.Sleep(100 * time.Millisecond)
	if n := f.waits(); n != 1 {
		t.Errorf("%d requests, want 1", n)
	}
	f.Changed()
	f.eventually("a new key begins anew", func() bool { return f.waits() == 2 })
}

func TestItComesBack(t *testing.T) {
	f := setup(t)
	for name, change := range map[string]func(*actatest.Server, bool){
		"too old": func(s *actatest.Server, on bool) { s.TooOld = on },
		"down":    func(s *actatest.Server, on bool) { s.Down = on },
	} {
		f.acta.Set(func(s *actatest.Server) { change(s, true) })
		if f.stop == nil {
			f.run()
		}
		f.eventually(name+": it says so", func() bool { return f.state().Problem != "" })
		f.acta.Set(func(s *actatest.Server) { change(s, false) })
		if a, _, ok := f.ask("2026-12-01", 5*time.Second); !ok || a.Error != acta.DayEmpty || f.state().Problem != "" {
			t.Errorf("%s: %v %+v, %+v", name, ok, a, f.state())
		}
	}
}

func TestPauses(t *testing.T) {
	s := New(nil)
	for _, c := range []struct {
		before    int
		err       error
		from, max time.Duration
	}{
		{0, context.DeadlineExceeded, 5 * time.Second, 7 * time.Second},
		{3, context.DeadlineExceeded, 40 * time.Second, 50 * time.Second},
		{6, context.DeadlineExceeded, 5 * time.Minute, 375 * time.Second},
		{500, context.DeadlineExceeded, 5 * time.Minute, 375 * time.Second},
		{0, acta.ErrNoQuestions, 5 * time.Minute, 375 * time.Second},
		{0, &acta.Later{Pause: 30 * time.Second}, 30 * time.Second, 30 * time.Second},
		{0, &acta.Later{Pause: 48 * time.Hour}, time.Hour, time.Hour},
		{2, &acta.Later{}, 20 * time.Second, 25 * time.Second},
	} {
		if d := s.pause(c.before, c.err); d < c.from || d > c.max {
			t.Errorf("after %d and %v: %v, want %v to %v", c.before, c.err, d, c.from, c.max)
		}
	}
}
