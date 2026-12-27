package api

import (
	"net/http"
	"sort"
	"time"

	"screen-dvr/internal/blocks"
	"screen-dvr/internal/clock"
	"screen-dvr/internal/db"
	"screen-dvr/internal/recorded"
	"screen-dvr/internal/suggest"
)

type block struct {
	Start         int64  `json:"start"`
	End           int64  `json:"end"`
	Topic         string `json:"topic"`
	ActiveSeconds int    `json:"activeSeconds"`
	Parts         []part `json:"parts"`
	Pattern       string `json:"pattern"` // what a rule for this block would look for
	RuleID        int64  `json:"ruleId"`
	// RuleText says what the rule found.
	RuleText string `json:"ruleText"`
	// Private: a rule says that nobody books this.
	Private     bool   `json:"private"`
	ProjectID   string `json:"projectId"`
	Project     string `json:"project"`
	ActivityID  string `json:"activityId"`
	Description string `json:"description"`
	// Suggestion is a guess when no rule fits, or nil when nothing was booked yet.
	Suggestion *suggest.Suggestion `json:"suggestion"`
}

type part struct {
	Program string `json:"program"`
	Title   string `json:"title"`
	Seconds int    `json:"seconds"`
}

type entry struct {
	clock.Task
	ID       string `json:"id"`
	Start    int64  `json:"start"`
	End      int64  `json:"end"`
	Customer string `json:"customer"`
	Mine     bool   `json:"mine"`  // booked from here, can be taken back
	Timer    bool   `json:"timer"` // the running timer, not an entry yet
	// Waiting is the id of what has yet to go to ActaTempus, or 0.
	Waiting int64  `json:"waiting"`
	Problem string `json:"problem"`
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
	Connected     bool      `json:"connected"` // there is an address and a key
	Writable      bool      `json:"writable"`
	ActaError     string    `json:"actaError"`
}

func (s *Server) getDay(r *http.Request) (any, error) {
	day, from, to, err := dayOf(r)
	if err != nil {
		return nil, err
	}
	rec, err := recorded.Between(from, to)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	view := dayView{Day: day, Start: from.UnixMilli(), End: to.UnixMilli(),
		Timeline: timeline(rec.Segments), Blocks: []block{}, Entries: []entry{}}
	for _, g := range rec.Segments {
		view.ActiveSeconds += int(g.End.Sub(g.Start).Seconds())
	}
	if err := s.loadEntries(r, &view, from, to, now); err != nil {
		return nil, err
	}

	busy := make([]blocks.Interval, 0, len(view.Entries))
	for _, e := range view.Entries {
		busy = append(busy, blocks.Interval{Start: time.UnixMilli(e.Start), End: time.UnixMilli(e.End)})
	}
	for _, b := range rec.Blocks(busy, now) {
		out := block{Start: b.Start.UnixMilli(), End: b.End.UnixMilli(), Topic: b.Topic,
			ActiveSeconds: int(b.Active.Seconds()), Parts: []part{}}
		for _, p := range b.Parts {
			out.Parts = append(out.Parts, part{blocks.ProgramName(p.Process), p.Title, p.Seconds})
		}
		if b.Rule != nil {
			out.RuleID, out.ProjectID, out.Project = b.Rule.ID, b.Rule.ProjectID, b.Rule.Project
			out.ActivityID, out.Description = b.Rule.ActivityID, b.Rule.Description
			out.RuleText, out.Private = ruleText(*b.Rule), b.Rule.Private
		} else if b.Strong {
			out.Pattern = b.Topic
		}
		view.Blocks = append(view.Blocks, out)
	}
	if view.Connected {
		if err := s.suggestions(&view, rec.Segments, now); err != nil {
			return nil, err
		}
	}
	return view, nil
}

func ruleText(r blocks.Rule) string {
	where := "Fenstertitel"
	if r.Field == "process" {
		where = "Programm"
	}
	return where + " enthält „" + r.Pattern + "“"
}

// loadEntries fills in what is booked, what waits to be booked and the timer.
// A day without ActaTempus still shows.
func (s *Server) loadEntries(r *http.Request, view *dayView, from, to, now time.Time) error {
	ctx, cancel := withTimeout(r)
	defer cancel()
	days, err := s.Clock.Between(ctx, from, from)
	if err != nil {
		return err
	}
	view.Connected, view.ActaError = days.State.Connected, days.State.Error
	view.Writable = days.State.Writable(from, now)
	view.Entries, err = shown(days, from, to, now)
	if err != nil || !days.Missing {
		return err
	}
	// Never fetched: what was booked from here is better than nothing.
	bookings, err := db.BookingsBetween(from, to)
	for _, b := range bookings {
		view.Entries = append(view.Entries, entry{ID: b.EntryID, Start: b.Start, End: b.End,
			Task: clock.Task{Project: b.Project, Description: b.Description}})
	}
	sortEntries(view.Entries)
	return err
}

// shown is what a page shows of some days, the running timer as an entry too.
func shown(days clock.Days, from, to, now time.Time) ([]entry, error) {
	out := []entry{}
	for _, e := range days.Entries {
		mine := false
		if e.Waiting == 0 {
			op, err := db.BookingOperation(e.ID)
			if err != nil {
				return nil, err
			}
			mine = op != ""
		}
		out = append(out, entry{Task: e.Task, ID: e.ID, Start: e.Start, End: e.End, Customer: e.Customer,
			Mine: mine, Waiting: e.Waiting, Problem: e.Problem})
	}
	if t := days.State.Timer; t != nil {
		start, end := max(t.Start, from.UnixMilli()), min(now.UnixMilli(), to.UnixMilli())
		if start <= end && t.Start < to.UnixMilli() {
			out = append(out, entry{Task: t.Task, ID: "timer", Start: start, End: end, Timer: true, Problem: t.Problem})
		}
	}
	sortEntries(out)
	return out, nil
}

func sortEntries(list []entry) {
	sort.SliceStable(list, func(i, j int) bool { return list[i].Start < list[j].Start })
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
			name := rule.Project
			if rule.Private {
				name = "Privat"
			}
			topics[name] += d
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
