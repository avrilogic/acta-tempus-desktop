package api

import (
	"slices"
	"time"

	"screen-dvr/internal/acta"
	"screen-dvr/internal/blocks"
	"screen-dvr/internal/clock"
	"screen-dvr/internal/db"
	"screen-dvr/internal/suggest"
)

// learnEvery: the bookings of weeks change little between two looks at a page.
const learnEvery = 5 * time.Minute

// learned is what the bookings of the last weeks say about windows, or nil
// when nothing is booked yet.
func (s *Server) learned(now time.Time) (*suggest.Model, error) {
	s.mu.Lock()
	model, at := s.model, s.modelAt
	s.mu.Unlock()
	if model != nil && now.Sub(at) < learnEvery {
		return model, nil
	}
	entries, err := s.Clock.Past()
	if err != nil {
		return nil, err
	}
	booked := bookings(entries, s.knownCatalog())
	if len(booked) == 0 {
		return nil, nil
	}
	first := booked[0].Start
	from := time.Date(first.Year(), first.Month(), first.Day(), 0, 0, 0, 0, first.Location())
	segs, err := db.ActivityBetween(from, now)
	if err != nil {
		return nil, err
	}
	model = suggest.Learn(segs, booked)
	s.mu.Lock()
	s.model, s.modelAt = model, now
	s.mu.Unlock()
	return model, nil
}

// unlearn lets the next look at a day start over.
func (s *Server) unlearn() {
	s.mu.Lock()
	s.model = nil
	s.mu.Unlock()
}

// bookings are the entries that a new one could be like: nobody books on a
// project that is closed.
func bookings(entries []clock.Entry, cat acta.Catalog) []suggest.Booking {
	var out []suggest.Booking
	for _, e := range entries {
		open := func(p acta.Project) bool { return p.ID == e.ProjectID }
		if e.ProjectID == "" || (len(cat.Projects) > 0 && !slices.ContainsFunc(cat.Projects, open)) {
			continue
		}
		t := suggest.Task{ProjectID: e.ProjectID, Project: e.Project}
		if slices.ContainsFunc(cat.Activities, func(a acta.Activity) bool { return a.ID == e.ActivityID }) {
			t.ActivityID, t.Activity = e.ActivityID, e.Activity
		}
		out = append(out, suggest.Booking{Start: time.UnixMilli(e.Start), End: time.UnixMilli(e.End), Task: t})
	}
	slices.SortStableFunc(out, func(a, b suggest.Booking) int { return a.Start.Compare(b.Start) })
	return out
}

// suggestions fills in what the blocks without a rule probably were.
func (s *Server) suggestions(view *dayView, segs []blocks.Segment, now time.Time) error {
	model, err := s.learned(now)
	if err != nil || model == nil {
		return err
	}
	var around []suggest.Booking
	for _, e := range view.Entries {
		around = append(around, near(e.Start, e.End, e.ProjectID, e.Project))
	}
	for _, b := range view.Blocks {
		around = append(around, near(b.Start, b.End, b.ProjectID, b.Project))
	}
	for i := range view.Blocks {
		if b := &view.Blocks[i]; b.RuleID == 0 {
			guess := model.Suggest(time.UnixMilli(b.Start), time.UnixMilli(b.End), segs, around)
			b.Suggestion = &guess
		}
	}
	return nil
}

func near(start, end int64, projectID, project string) suggest.Booking {
	return suggest.Booking{Start: time.UnixMilli(start), End: time.UnixMilli(end),
		Task: suggest.Task{ProjectID: projectID, Project: project}}
}
