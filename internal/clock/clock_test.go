package clock

import (
	"context"
	"errors"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"screen-dvr/internal/acta"
	"screen-dvr/internal/acta/actatest"
	"screen-dvr/internal/db"
)

var (
	dvr = Task{ProjectID: "p_dvr", Project: "ActaTempus Desktop"}
	web = Task{ProjectID: "p_web", Project: "Website", Description: "Startseite"}
)

type fixture struct {
	*Service
	t       *testing.T
	acta    *actatest.Server
	at      time.Time
	offline bool
}

// setup begins today at 9.
func setup(t *testing.T) *fixture {
	t.Helper()
	if err := db.Open(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	f := &fixture{t: t, acta: &actatest.Server{}, at: midnight(time.Now()).Add(9 * time.Hour)}
	srv := httptest.NewServer(f.acta)
	t.Cleanup(srv.Close)
	gone := httptest.NewServer(nil)
	gone.Close()
	f.Service = New(func() (*acta.Client, error) {
		if f.offline {
			return acta.New(gone.URL, actatest.Key, "test")
		}
		return acta.New(srv.URL, actatest.Key, "test")
	})
	f.now = func() time.Time { return f.at }
	f.Sync(context.Background())
	return f
}

func (f *fixture) ok(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) state() State {
	f.t.Helper()
	st, err := f.State()
	f.ok(err)
	return st
}

func (f *fixture) goes(offline bool, after time.Duration) {
	f.offline, f.at = offline, f.at.Add(after)
	if !offline {
		f.Sync(context.Background())
	}
}

func (f *fixture) booked(want ...string) {
	f.t.Helper()
	if got := f.acta.Booked(); !slices.Equal(got, want) {
		f.t.Fatalf("booked %q, want %q", got, want)
	}
	if st := f.state(); len(st.Waiting) > 0 {
		f.t.Fatalf("still waiting: %+v", st.Waiting)
	}
}

func TestStartSwitchStop(t *testing.T) {
	f := setup(t)
	f.ok(f.Start(dvr, time.Time{}))
	if project, _, since := f.acta.Timer(); project != "p_dvr" || !since.Equal(f.at) {
		t.Fatalf("timer %s since %s", project, since)
	}
	f.at = f.at.Add(time.Hour)
	f.ok(f.Start(web, time.Time{}))
	f.ok(f.Describe("Fußzeile"))
	f.at = f.at.Add(30 * time.Minute)
	f.ok(f.Stop(f.at.Add(-10 * time.Minute)))
	f.booked("p_dvr 09:00–10:00", "p_web 10:00–10:20 Fußzeile")
	st := f.state()
	if st.Timer != nil || st.BookedMs != (80*time.Minute).Milliseconds() || !st.Online {
		t.Fatalf("state %+v", st)
	}
	if len(st.Recent) != 2 || st.Recent[0].ProjectID != "p_web" {
		t.Fatalf("recent %+v", st.Recent)
	}
}

// A whole day on the road: nothing reaches ActaTempus until the evening.
func TestOffline(t *testing.T) {
	f := setup(t)
	f.goes(true, 0)
	f.ok(f.Start(dvr, time.Time{}))
	f.ok(f.Describe("Im Zug"))
	f.goes(true, time.Hour)
	f.ok(f.Start(web, time.Time{}))
	f.goes(true, time.Hour)
	f.ok(f.Stop(time.Time{}))
	id, err := f.Book("r1", dvr, f.at.Add(time.Hour), f.at.Add(2*time.Hour), false)
	if err == nil {
		t.Fatal("booked the future")
	}
	f.goes(true, 3*time.Hour)
	if _, err := f.Book("r2", dvr, f.at.Add(-6*time.Hour), f.at.Add(-4*time.Hour), false); err == nil {
		t.Fatal("booked over what waits")
	}
	id, err = f.Book("r3", dvr, f.at.Add(-2*time.Hour), f.at.Add(-time.Hour), false)
	f.ok(err)
	st := f.state()
	if id != "" || st.Online || st.Error == "" || len(st.Waiting) != 3 || st.BookedMs != (3*time.Hour).Milliseconds() {
		t.Fatalf("id %q, state %+v", id, st)
	}
	f.goes(false, 0)
	f.booked("p_dvr 09:00–10:00 Im Zug", "p_web 10:00–11:00 Startseite", "p_dvr 12:00–13:00")
}

func TestStopOfAKnownTimerOffline(t *testing.T) {
	f := setup(t)
	f.ok(f.Start(dvr, time.Time{}))
	f.goes(true, time.Hour)
	f.ok(f.Describe("Unterwegs"))
	f.ok(f.Stop(time.Time{}))
	if st := f.state(); st.Timer != nil || len(st.Waiting) != 2 {
		t.Fatalf("state %+v", st)
	}
	f.goes(false, 2*time.Hour)
	f.booked("p_dvr 09:00–10:00 Unterwegs")
}

// The calls arrive, their answers do not.
func TestLostAnswers(t *testing.T) {
	f := setup(t)
	f.acta.Set(func(s *actatest.Server) { s.DropAnswers = 1 })
	f.ok(f.Start(dvr, time.Time{}))
	f.at = f.at.Add(time.Hour)
	f.acta.Set(func(s *actatest.Server) { s.DropAnswers = 2 })
	f.ok(f.Stop(time.Time{}))
	f.goes(false, 0)
	f.goes(false, 0)
	f.booked("p_dvr 09:00–10:00")
}

// Somebody started a timer in the browser meanwhile.
func TestRefusedStart(t *testing.T) {
	f := setup(t)
	f.goes(true, 0)
	f.ok(f.Start(dvr, time.Time{}))
	f.acta.SetTimer("p_web", f.at.Add(2*time.Hour))
	f.goes(false, time.Hour)
	st := f.state()
	if st.Timer == nil || st.Timer.Problem == "" {
		t.Fatalf("timer %+v", st.Timer)
	}
	f.ok(f.Stop(time.Time{}))
	f.booked("p_dvr 09:00–10:00")
	if project, _, _ := f.acta.Timer(); project != "p_web" {
		t.Fatal("the other timer is gone")
	}
}

func TestRefusedAtOnce(t *testing.T) {
	f := setup(t)
	f.acta.SetTimer("p_web", f.at.Add(-time.Hour))
	var no *acta.Refusal
	if err := f.Start(dvr, time.Time{}); !errors.As(err, &no) {
		t.Fatalf("start: %v", err)
	}
	st := f.state()
	if len(st.Waiting) != 0 || st.Timer == nil || st.Timer.ProjectID != "p_web" {
		t.Fatalf("state %+v", st)
	}
}

// The timer was stopped in the browser: that booking counts.
func TestStoppedElsewhere(t *testing.T) {
	f := setup(t)
	f.ok(f.Start(dvr, time.Time{}))
	f.goes(true, time.Hour)
	f.ok(f.Stop(time.Time{}))
	f.acta.SetTimer("", time.Time{})
	f.goes(false, 0)
	f.booked()
}

func TestRefusedEntryCanBeCorrected(t *testing.T) {
	f := setup(t)
	f.goes(true, 2*time.Hour)
	_, err := f.Book("r1", dvr, f.at.Add(-2*time.Hour), f.at.Add(-time.Hour), false)
	f.ok(err)
	f.acta.Add("p_web", "Anruf", f.at.Add(-90*time.Minute), f.at.Add(-time.Hour))
	f.goes(false, 0)
	st := f.state()
	if len(st.Waiting) != 1 || st.Waiting[0].Problem == "" {
		t.Fatalf("waiting %+v", st.Waiting)
	}
	f.ok(f.Retry(st.Waiting[0].ID, func(op *db.Op) { op.End = f.at.Add(-90 * time.Minute).UnixMilli() }))
	f.booked("p_web 09:30–10:00 Anruf", "p_dvr 09:00–09:30")
}

func TestStempeluhr(t *testing.T) {
	f := setup(t)
	if err := f.ClockIn(); err == nil {
		t.Fatal("stamped although the entries count")
	}
	f.acta.Set(func(s *actatest.Server) { s.Clock = true })
	f.goes(false, 0)
	f.ok(f.ClockIn())
	f.ok(f.Start(dvr, time.Time{}))
	f.goes(true, 2*time.Hour)
	f.ok(f.ClockOut())
	st := f.state()
	if st.Clock.In || st.Clock.DoneMs != (2*time.Hour).Milliseconds() || st.Timer != nil {
		t.Fatalf("clock %+v, timer %+v", st.Clock, st.Timer)
	}
	f.goes(false, time.Hour)
	f.booked("p_dvr 09:00–11:00")
	if st := f.state(); st.Clock.In || st.Clock.DoneMs != (2*time.Hour).Milliseconds() {
		t.Fatalf("clock %+v", st.Clock)
	}
}

func TestDaysWithoutConnection(t *testing.T) {
	f := setup(t)
	yesterday := f.at.AddDate(0, 0, -1)
	f.acta.Add("p_web", "Gestern", yesterday, yesterday.Add(time.Hour))
	f.history = ""
	f.goes(false, 0)
	f.goes(true, 0)
	days, err := f.Between(context.Background(), yesterday, f.at)
	f.ok(err)
	if days.Live || days.Missing || len(days.Entries) != 1 || days.Entries[0].Description != "Gestern" {
		t.Fatalf("days %+v", days)
	}
	if days, _ = f.Between(context.Background(), f.at.AddDate(0, -3, 0), f.at); !days.Missing {
		t.Fatal("a day that was never fetched counts as empty")
	}
}

// What waits is not booked for somebody else.
func TestAnotherPerson(t *testing.T) {
	f := setup(t)
	f.goes(true, time.Hour)
	_, err := f.Book("r1", dvr, f.at.Add(-time.Hour), f.at, false)
	f.ok(err)
	c, err := f.client()
	f.ok(err)
	if err := f.Connect(c, acta.Who{}); err == nil {
		t.Fatal("connected although entries of another person wait")
	}
	f.ok(f.Discard(f.state().Waiting[0].ID))
	f.ok(f.Connect(c, acta.Who{}))
}

func TestForgottenPresence(t *testing.T) {
	f := setup(t)
	f.acta.Set(func(s *actatest.Server) { s.Clock = true })
	f.goes(false, 0)
	f.goes(true, 0)
	f.ok(f.ClockIn())
	f.goes(true, 24*time.Hour) // nobody stamped out, still no connection
	if c := f.state().Clock; c.In || !c.Unresolved {
		t.Fatalf("clock %+v", c)
	}
	f.ok(f.ClockIn())
	if c := f.state().Clock; !c.In || !c.Unresolved || c.Since != f.at.UnixMilli() {
		t.Fatalf("clock %+v", c)
	}
}

func TestServerMoved(t *testing.T) {
	f := setup(t)
	f.goes(true, time.Hour)
	_, err := f.Book("r1", dvr, f.at.Add(-time.Hour), f.at, false)
	f.ok(err)
	moved, err := acta.New("https://new.example", actatest.Key, "test")
	f.ok(err)
	who := *f.who
	if err := f.Connect(moved, who); err == nil {
		t.Fatal("what waits would go to another server")
	}
	f.ok(f.Moved(moved))
	f.ok(f.Connect(moved, who))
	if n := len(f.state().Waiting); n != 1 {
		t.Errorf("%d wait, want 1", n)
	}
}
