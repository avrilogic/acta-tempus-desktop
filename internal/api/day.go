package api

import (
	"errors"
	"net/http"
	"sort"
	"time"

	"screen-dvr/internal/acta"
	"screen-dvr/internal/blocks"
	"screen-dvr/internal/db"
	"screen-dvr/internal/state"
)

type block struct {
	Start         int64  `json:"start"`
	End           int64  `json:"end"`
	Topic         string `json:"topic"`
	ActiveSeconds int    `json:"activeSeconds"`
	Parts         []part `json:"parts"`
	Pattern       string `json:"pattern"` // what a rule for this block would look for
	RuleID        int64  `json:"ruleId"`
	ProjectID     string `json:"projectId"`
	Project       string `json:"project"`
	ActivityID    string `json:"activityId"`
	Description   string `json:"description"`
}

type part struct {
	Program string `json:"program"`
	Title   string `json:"title"`
	Seconds int    `json:"seconds"`
}

type entry struct {
	ID          string `json:"id"`
	Start       int64  `json:"start"`
	End         int64  `json:"end"`
	Project     string `json:"project"`
	Customer    string `json:"customer"`
	Activity    string `json:"activity"`
	Description string `json:"description"`
	Mine        bool   `json:"mine"`  // booked from here, can be taken back
	Timer       bool   `json:"timer"` // the running timer, not an entry yet
}

type stretch struct {
	Start   int64  `json:"start"`
	End     int64  `json:"end"`
	Program string `json:"program"`
}

type dayView struct {
	Day           string    `json:"day"`
	Start         int64     `json:"start"`
	End           int64     `json:"end"`
	ActiveSeconds int       `json:"activeSeconds"`
	Timeline      []stretch `json:"timeline"`
	Blocks        []block   `json:"blocks"`
	Entries       []entry   `json:"entries"`
	Connected     bool      `json:"connected"` // the entries come from ActaTempus
	Writable      bool      `json:"writable"`
	ActaError     string    `json:"actaError"`
}

func (s *Server) getDay(r *http.Request) (any, error) {
	day, from, to, err := dayOf(r)
	if err != nil {
		return nil, err
	}
	segs, err := db.ActivityBetween(from, to)
	if err != nil {
		return nil, err
	}
	rules, err := db.Rules()
	if err != nil {
		return nil, err
	}
	now := time.Now()
	view := dayView{Day: day, Start: from.UnixMilli(), End: to.UnixMilli(),
		Timeline: timeline(segs), Blocks: []block{}, Entries: []entry{}}
	for _, g := range segs {
		view.ActiveSeconds += int(g.End.Sub(g.Start).Seconds())
	}
	if err := s.loadEntries(r, &view, from, to, now); err != nil {
		return nil, err
	}

	busy := make([]blocks.Interval, 0, len(view.Entries))
	for _, e := range view.Entries {
		busy = append(busy, blocks.Interval{Start: time.UnixMilli(e.Start), End: time.UnixMilli(e.End)})
	}
	cfg := state.Config()
	for _, b := range blocks.Build(segs, rules, busy, blocks.Options{
		Gap: time.Duration(cfg.BlockGapMinutes) * time.Minute,
		Min: time.Duration(cfg.BlockMinMinutes) * time.Minute,
		Now: now,
	}) {
		out := block{Start: b.Start.UnixMilli(), End: b.End.UnixMilli(), Topic: b.Topic,
			ActiveSeconds: int(b.Active.Seconds()), Parts: []part{}}
		for _, p := range b.Parts {
			out.Parts = append(out.Parts, part{blocks.ProgramName(p.Process), p.Title, p.Seconds})
		}
		if b.Rule != nil {
			out.RuleID, out.ProjectID, out.Project = b.Rule.ID, b.Rule.ProjectID, b.Rule.Project
			out.ActivityID, out.Description = b.Rule.ActivityID, b.Rule.Description
		} else if b.Strong {
			out.Pattern = b.Topic
		}
		view.Blocks = append(view.Blocks, out)
	}
	return view, nil
}

// loadEntries fills in what is booked: from ActaTempus, or, when it cannot be
// reached, what was booked from here. A day without ActaTempus still shows.
func (s *Server) loadEntries(r *http.Request, view *dayView, from, to, now time.Time) error {
	client, err := s.client()
	if err == nil {
		ctx, cancel := withTimeout(r)
		defer cancel()
		var d acta.Day
		if d, err = client.Day(ctx, view.Day); err == nil {
			view.Connected, view.Writable = true, d.Writable
			return addEntries(view, d, from, to, now)
		}
	}
	if !errors.Is(err, acta.ErrNoKey) {
		view.ActaError = err.Error()
	}
	bookings, err := db.BookingsBetween(from, to)
	if err != nil {
		return err
	}
	for _, b := range bookings {
		view.Entries = append(view.Entries, entry{ID: b.EntryID, Start: b.Start, End: b.End,
			Project: b.Project, Description: b.Description})
	}
	return nil
}

func addEntries(view *dayView, d acta.Day, from, to, now time.Time) error {
	for _, e := range d.Entries {
		op, err := db.BookingOperation(e.ID)
		if err != nil {
			return err
		}
		view.Entries = append(view.Entries, entry{ID: e.ID, Start: e.Start.UnixMilli(), End: e.End.UnixMilli(),
			Project: e.Project, Customer: deref(e.Customer), Activity: deref(e.Activity),
			Description: e.Description, Mine: op != ""})
	}
	if t := d.Timer; t.Running && t.Here && t.Since.Before(to) && now.After(from) {
		start, end := t.Since, now
		if start.Before(from) {
			start = from
		}
		if end.After(to) {
			end = to
		}
		view.Entries = append(view.Entries, entry{ID: "timer", Start: start.UnixMilli(), End: end.UnixMilli(),
			Project: t.Project, Description: t.Description, Timer: true})
	}
	sort.SliceStable(view.Entries, func(i, j int) bool { return view.Entries[i].Start < view.Entries[j].Start })
	return nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// timeline joins neighbouring segments of one program, for drawing.
func timeline(segs []blocks.Segment) []stretch {
	out := []stretch{}
	for _, g := range segs {
		p := blocks.ProgramName(g.Process)
		start, end := g.Start.UnixMilli(), g.End.UnixMilli()
		if n := len(out); n > 0 && out[n-1].Program == p && start-out[n-1].End < 5000 {
			out[n-1].End = end
			continue
		}
		out = append(out, stretch{start, end, p})
	}
	return out
}

type sum struct {
	Name    string `json:"name"`
	Seconds int    `json:"seconds"`
}

func (s *Server) getStats(r *http.Request) (any, error) {
	from, to, err := span(r)
	if err != nil {
		return nil, err
	}
	segs, err := db.ActivityBetween(from, to)
	if err != nil {
		return nil, err
	}
	rules, err := db.Rules()
	if err != nil {
		return nil, err
	}
	programs, topics, days := map[string]time.Duration{}, map[string]time.Duration{}, map[string]time.Duration{}
	var total time.Duration
	for _, g := range segs {
		d := g.End.Sub(g.Start)
		total += d
		programs[blocks.ProgramName(g.Process)] += d
		if rule := blocks.Match(g.Process, g.Title, rules); rule != nil {
			topics[rule.Project] += d
		} else if w := blocks.Workspace(g.Process, g.Title); w != "" {
			topics[w] += d
		}
		days[g.Start.Format(db.DayLayout)] += d
	}
	byDay := sums(days)
	sort.Slice(byDay, func(i, j int) bool { return byDay[i].Name < byDay[j].Name })
	return struct {
		Seconds  int   `json:"seconds"`
		Programs []sum `json:"programs"`
		Topics   []sum `json:"topics"`
		Days     []sum `json:"days"`
	}{int(total.Seconds()), sums(programs), sums(topics), byDay}, nil
}

// sums sorts by time, the longest first.
func sums(m map[string]time.Duration) []sum {
	out := make([]sum, 0, len(m))
	for k, d := range m {
		out = append(out, sum{k, int(d.Seconds())})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Seconds != out[j].Seconds {
			return out[i].Seconds > out[j].Seconds
		}
		return out[i].Name < out[j].Name
	})
	return out
}
