// Package suggest finds out what a stretch of time that nobody booked yet was
// for. It compares the windows of that time with those in front during earlier
// bookings: the folder in the editor, web pages, words of the titles, the
// program, and what is booked right before and after. It knows nothing about the
// database or ActaTempus, and nothing of it leaves the computer.
package suggest

import (
	"fmt"
	"sort"
	"time"

	"screen-dvr/internal/blocks"
)

// Task is what a stretch can be booked on.
type Task struct {
	ProjectID  string `json:"projectId"`
	Project    string `json:"project"`
	ActivityID string `json:"activityId"`
	Activity   string `json:"activity"`
}

// Booking is time that is booked.
type Booking struct {
	Start, End time.Time
	Task       Task
}

// Sure is how well a suggestion is founded.
type Sure string

// The steps. Only High may be filled in for the person; Unclear names nothing.
const (
	High    Sure = "high"
	Maybe   Sure = "maybe"
	Unclear Sure = "unclear"
)

// Suggestion is a guess with what speaks for it.
type Suggestion struct {
	Sure Sure `json:"sure"`
	Task
	Reasons []string `json:"reasons"`
}

const (
	// atLeastHigh and atLeastMaybe are the scores for the steps, from 0 to 1.
	atLeastHigh, atLeastMaybe = 0.55, 0.3
	// ahead: a second project this close makes the first one doubtful.
	ahead = 0.2
	// little: seconds that a sign needs before it counts half.
	little = 600.0
	// One neighbour, or both, on the same project.
	oneSide, bothSides = 0.2, 0.35
	// next: what is booked further away is no neighbour.
	next = 15 * time.Minute
	// mostly: so much of the time has to agree on an activity.
	mostly = 0.6
	// maxReasons keeps the answer short.
	maxReasons = 3
)

// Model is what the earlier bookings teach.
type Model struct {
	signs map[string]*sign
	// Bookings counts what it learned from.
	Bookings int
}

// sign is something seen in a window: where that time went.
type sign struct {
	// seconds in front on days with bookings, booked or not: what one usually
	// does not book is no reason to book it.
	seconds  float64
	projects map[string]*part
}

type part struct {
	name     string
	seconds  float64
	bookings int
	last     int // the booking counted last
	// activities by id; "" is time without one.
	activities map[string]*activity
}

type activity struct {
	name    string
	seconds float64
}

// Learn reads the windows of some days and what was booked meanwhile. Both have
// to be in order. Days without any booking teach nothing: perhaps nobody was
// asked then.
func Learn(segs []blocks.Segment, booked []Booking) *Model {
	m := &Model{signs: map[string]*sign{}, Bookings: len(booked)}
	days := map[string]bool{}
	for _, b := range booked {
		days[dayOf(b.Start)] = true
	}
	cache := map[window][]Sign{}
	first := 0
	for _, s := range segs {
		if !days[dayOf(s.Start)] {
			continue
		}
		w := window{s.Process, s.Title}
		signs, ok := cache[w]
		if !ok {
			signs = Signs(s.Process, s.Title)
			cache[w] = signs
		}
		for _, g := range signs {
			m.sign(g.key).seconds += s.End.Sub(s.Start).Seconds()
		}
		for first < len(booked) && !booked[first].End.After(s.Start) {
			first++
		}
		for i := first; i < len(booked) && booked[i].Start.Before(s.End); i++ {
			d := overlap(s, booked[i]).Seconds()
			if d <= 0 {
				continue
			}
			for _, g := range signs {
				m.sign(g.key).add(booked[i].Task, i, d)
			}
		}
	}
	return m
}

type window struct{ process, title string }

func dayOf(t time.Time) string { return t.Format("2006-01-02") }

func overlap(s blocks.Segment, b Booking) time.Duration {
	start, end := s.Start, s.End
	if b.Start.After(start) {
		start = b.Start
	}
	if b.End.Before(end) {
		end = b.End
	}
	return end.Sub(start)
}

func (m *Model) sign(key string) *sign {
	g := m.signs[key]
	if g == nil {
		g = &sign{projects: map[string]*part{}}
		m.signs[key] = g
	}
	return g
}

func (g *sign) add(t Task, booking int, seconds float64) {
	p := g.projects[t.ProjectID]
	if p == nil {
		p = &part{last: -1, activities: map[string]*activity{}}
		g.projects[t.ProjectID] = p
	}
	if p.last != booking {
		p.last = booking
		p.bookings++
	}
	p.name = t.Project
	p.seconds += seconds
	a := p.activities[t.ActivityID]
	if a == nil {
		a = &activity{}
		p.activities[t.ActivityID] = a
	}
	a.name = t.Activity
	a.seconds += seconds
}

// weight is how much a sign speaks for a project: which part of its time went
// there, less when it was seen only for minutes or in a single booking.
func (g *sign) weight(p *part) float64 {
	n := float64(p.bookings)
	return p.seconds / (g.seconds + little) * n / (n + 1)
}

// vote is what a window says for one project.
type vote struct {
	weight float64
	sign   Sign
	part   *part
}

// Suggest names the project for a stretch from its windows and what is booked
// around it.
func (m *Model) Suggest(from, to time.Time, segs []blocks.Segment, around []Booking) Suggestion {
	seconds := map[window]float64{}
	var all float64
	for _, s := range segs {
		if d := overlap(s, Booking{Start: from, End: to}).Seconds(); d > 0 {
			seconds[window{s.Process, s.Title}] += d
			all += d
		}
	}
	scores := map[string]float64{}
	votes := map[string][]vote{} // weight times the share of the window
	names := map[string]string{}
	if all > 0 {
		for w, d := range seconds {
			for id, v := range m.votes(w) {
				v.weight *= d / all
				scores[id] += v.weight
				votes[id] = append(votes[id], v)
				names[id] = v.part.name
			}
		}
	}
	sides := neighbours(from, to, around)
	for id, side := range sides {
		add := oneSide
		if side.before && side.after {
			add = bothSides
		}
		scores[id] += (1 - scores[id]) * add
		names[id] = side.name
	}

	best, second := top(scores)
	out := Suggestion{Sure: Unclear, Reasons: []string{}}
	score := scores[best]
	if best == "" || score < atLeastMaybe {
		return out
	}
	out.Sure = Maybe
	if score >= atLeastHigh && score-scores[second] >= ahead {
		out.Sure = High
	}
	out.ProjectID, out.Project = best, names[best]
	out.ActivityID, out.Activity = activityOf(votes[best])
	out.Reasons = append(reasons(votes[best]), sides[best].reason()...)
	return out
}

// votes returns the strongest sign of a window for each project.
func (m *Model) votes(w window) map[string]vote {
	out := map[string]vote{}
	for _, g := range Signs(w.process, w.title) {
		known := m.signs[g.key]
		if known == nil {
			continue
		}
		for id, p := range known.projects {
			// Signs come with the most telling kind first; that one wins a tie.
			if v := known.weight(p); v > out[id].weight {
				out[id] = vote{v, g, p}
			}
		}
	}
	return out
}

func top(scores map[string]float64) (best, second string) {
	ids := make([]string, 0, len(scores))
	for id := range scores {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		if scores[ids[i]] != scores[ids[j]] {
			return scores[ids[i]] > scores[ids[j]]
		}
		return ids[i] < ids[j]
	})
	if len(ids) > 0 {
		best = ids[0]
	}
	if len(ids) > 1 {
		second = ids[1]
	}
	return best, second
}

// activityOf is the activity of nearly all of the time that speaks for the
// project, or none.
func activityOf(votes []vote) (id, name string) {
	sums, names := map[string]float64{}, map[string]string{}
	var all float64
	for _, v := range votes {
		all += v.weight
		for id, a := range v.part.activities {
			sums[id] += v.weight * a.seconds / v.part.seconds
			names[id] = a.name
		}
	}
	for id, sum := range sums {
		if id != "" && sum >= mostly*all {
			return id, names[id]
		}
	}
	return "", ""
}

// reasons names the signs that count the most.
func reasons(votes []vote) []string {
	sums, signs := map[string]float64{}, map[string]vote{}
	for _, v := range votes {
		sums[v.sign.key] += v.weight
		signs[v.sign.key] = v
	}
	keys := make([]string, 0, len(sums))
	var all float64
	for k, sum := range sums {
		keys = append(keys, k)
		all += sum
	}
	sort.Slice(keys, func(i, j int) bool {
		if sums[keys[i]] != sums[keys[j]] {
			return sums[keys[i]] > sums[keys[j]]
		}
		return keys[i] < keys[j]
	})
	out := []string{}
	for _, k := range keys[:min(len(keys), maxReasons)] {
		if len(out) > 0 && sums[k] < all/10 {
			break // hardly counts
		}
		n := signs[k].part.bookings
		word := "Buchungen"
		if n == 1 {
			word = "Buchung"
		}
		out = append(out, fmt.Sprintf("%s (%d %s)", signs[k].sign.Show, n, word))
	}
	return out
}

type side struct {
	name          string
	before, after bool
}

func (s side) reason() []string {
	switch {
	case s.before && s.after:
		return []string{"davor und danach dasselbe Projekt"}
	case s.before:
		return []string{"davor dasselbe Projekt"}
	case s.after:
		return []string{"danach dasselbe Projekt"}
	}
	return nil
}

// neighbours are the projects right before and after a stretch.
func neighbours(from, to time.Time, around []Booking) map[string]side {
	out := map[string]side{}
	var before, after *Booking
	for i := range around {
		b := &around[i]
		if b.Task.ProjectID == "" {
			continue
		}
		if !b.End.After(from) && from.Sub(b.End) < next && (before == nil || b.End.After(before.End)) {
			before = b
		}
		if !b.Start.Before(to) && b.Start.Sub(to) < next && (after == nil || b.Start.Before(after.Start)) {
			after = b
		}
	}
	if before != nil {
		out[before.Task.ProjectID] = side{name: before.Task.Project, before: true}
	}
	if after != nil {
		s := out[after.Task.ProjectID]
		s.name, s.after = after.Task.Project, true
		out[after.Task.ProjectID] = s
	}
	return out
}
