package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"screen-dvr/internal/clock"
	"screen-dvr/internal/db"
)

// clocked runs something and answers with the state after it.
func (s *Server) clocked(fn func() error) func(*http.Request) (any, error) {
	return func(*http.Request) (any, error) {
		if err := fn(); err != nil {
			return nil, err
		}
		return s.Clock.State()
	}
}

// moment is a time that a page sent; 0 means now.
func moment(ms int64) time.Time {
	if ms == 0 {
		return time.Time{}
	}
	return time.UnixMilli(ms)
}

func (s *Server) startTimer(r *http.Request) (any, error) {
	var in struct {
		clock.Task
		At int64 `json:"at"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return s.clocked(func() error { return s.Clock.Start(s.named(in.Task), moment(in.At)) })(r)
}

func (s *Server) stopTimer(r *http.Request) (any, error) {
	var in struct {
		At int64 `json:"at"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return s.clocked(func() error { return s.Clock.Stop(moment(in.At)) })(r)
}

func (s *Server) describeTimer(r *http.Request) (any, error) {
	var in struct {
		Description string `json:"description"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return s.clocked(func() error { return s.Clock.Describe(strings.TrimSpace(in.Description)) })(r)
}

func waitingID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, invalid("Diese Buchung gibt es nicht.")
	}
	return id, nil
}

// correctWaiting changes a booking that ActaTempus does not have.
func (s *Server) correctWaiting(r *http.Request) (any, error) {
	id, err := waitingID(r)
	if err != nil {
		return nil, err
	}
	var in struct {
		clock.Task
		Start int64 `json:"start"`
		End   int64 `json:"end"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	task := s.named(in.Task)
	return s.clocked(func() error {
		return s.Clock.Retry(id, func(op *db.Op) {
			op.Start, op.End = in.Start, in.End
			op.ProjectID, op.Project = task.ProjectID, task.Project
			op.ActivityID, op.Activity, op.Description = task.ActivityID, task.Activity, task.Description
		})
	})(r)
}

func (s *Server) retryWaiting(r *http.Request) (any, error) {
	id, err := waitingID(r)
	if err != nil {
		return nil, err
	}
	return s.clocked(func() error { return s.Clock.Retry(id, nil) })(r)
}

func (s *Server) discardWaiting(r *http.Request) (any, error) {
	id, err := waitingID(r)
	if err != nil {
		return nil, err
	}
	return s.clocked(func() error { return s.Clock.Discard(id) })(r)
}

// maxCalendarDays is a month as a calendar shows it.
const maxCalendarDays = 42

type calendarDay struct {
	Day   string `json:"day"`
	Start int64  `json:"start"`
	End   int64  `json:"end"`
	// Timeline is the time at the computer.
	Timeline      []stretch `json:"timeline"`
	ActiveSeconds int       `json:"activeSeconds"`
	Writable      bool      `json:"writable"`
}

type calendarView struct {
	Days      []calendarDay `json:"days"`
	Entries   []entry       `json:"entries"`
	Connected bool          `json:"connected"`
	ActaError string        `json:"actaError"`
	// Missing: without a connection some days are not known.
	Missing bool `json:"missing"`
}

func (s *Server) getCalendar(r *http.Request) (any, error) {
	from, _, err := db.DayRange(r.URL.Query().Get("from"))
	if err != nil {
		return nil, invalid("„Von“ ist kein Tag.")
	}
	last, to, err := db.DayRange(r.URL.Query().Get("to"))
	if err != nil {
		return nil, invalid("„Bis“ ist kein Tag.")
	}
	if last.Before(from) || last.Sub(from) > maxCalendarDays*24*time.Hour {
		return nil, invalid("So viele Tage zeigt der Kalender nicht.")
	}
	ctx, cancel := withTimeout(r)
	defer cancel()
	days, err := s.Clock.Between(ctx, from, last)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	out := calendarView{Days: []calendarDay{}, Connected: days.State.Connected, ActaError: days.State.Error, Missing: days.Missing}
	if out.Entries, err = shown(days, from, to, now); err != nil {
		return nil, err
	}
	for day := from; day.Before(to); day = day.AddDate(0, 0, 1) {
		next := day.AddDate(0, 0, 1)
		segs, err := db.ActivityBetween(day, next)
		if err != nil {
			return nil, err
		}
		d := calendarDay{Day: day.Format(db.DayLayout), Start: day.UnixMilli(), End: next.UnixMilli(),
			Timeline: timeline(segs), Writable: days.State.Writable(day, now)}
		for _, g := range segs {
			d.ActiveSeconds += int(g.End.Sub(g.Start).Seconds())
		}
		out.Days = append(out.Days, d)
	}
	return out, nil
}
