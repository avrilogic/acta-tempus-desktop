package clock

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"screen-dvr/internal/acta"
	"screen-dvr/internal/db"
)

// State is the clock as it stands, with what ActaTempus does not know yet.
type State struct {
	Connected bool `json:"connected"` // there is an address and a key
	Online    bool `json:"online"`    // the last call worked
	// Error says why not. It is empty before the first call.
	Error string `json:"error"`
	// Expired: the key does not work any more, so the person has to sign in.
	Expired  bool   `json:"expired"`
	CanBook  bool   `json:"canBook"`
	CanClock bool   `json:"canClock"`
	Timer    *Timer `json:"timer"`
	// Elsewhere: a timer runs in another organisation of the person.
	Elsewhere bool `json:"elsewhere"`
	// Mode is where working time comes from: "entries" or "clock", or empty
	// when nobody answered yet.
	Mode string `json:"mode"`
	// Clock is nil when working time comes from the entries, and when the key
	// may not stamp.
	Clock *Clock `json:"clock"`
	// BookedMs is what is booked today, without the running timer.
	BookedMs int64 `json:"bookedMs"`
	// LastEnd is where the last entry of today ends, or 0.
	LastEnd int64 `json:"lastEnd"`
	// Waiting is what has yet to go to ActaTempus, in order.
	Waiting []db.Op `json:"waiting"`
	Recent  []Task  `json:"recent"`

	who    *acta.Who
	unsure bool // nobody ever answered with this key
}

// Writable reports whether the key may book on the day of t.
func (st State) Writable(t, now time.Time) bool {
	return st.who != nil && st.who.Writable(midnight(t), now)
}

// Timer is the running timer. Times are Unix milliseconds.
type Timer struct {
	Task
	Start int64 `json:"start"`
	// From is where counting begins: Start, later by the pauses.
	From   int64 `json:"from"`
	Paused bool  `json:"paused"`
	// ElapsedMs is what a paused timer shows.
	ElapsedMs int64 `json:"elapsedMs"`
	// Problem is why ActaTempus did not take the start, or the stop.
	Problem string `json:"problem"`

	op   *db.Op // the start that ActaTempus does not know yet
	stop *db.Op // the stop that it refused
}

// Clock is the Stempeluhr of today.
type Clock struct {
	In    bool  `json:"in"`
	Since int64 `json:"since"`
	// DoneMs is the presence of today that has ended.
	DoneMs     int64 `json:"doneMs"`
	Unresolved bool  `json:"unresolved"`
}

// State returns the clock as it stands.
func (s *Service) State() (State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state()
}

// load reads what the last run of the program knew. It runs under the lock.
func (s *Service) load() error {
	if s.loaded {
		return nil
	}
	if _, err := db.Recall(cacheNow, &s.known); err != nil {
		return err
	}
	var who acta.Who
	ok, err := db.Recall(cacheWho, &who)
	if err != nil {
		return err
	}
	if ok {
		s.who = &who
	}
	_, err = s.client()
	s.connected = err == nil
	if err != nil && !errors.Is(err, acta.ErrNoKey) {
		s.failure = err
	}
	s.loaded = true
	return s.findRecent()
}

// state runs under the lock.
func (s *Service) state() (State, error) {
	if err := s.load(); err != nil {
		return State{}, err
	}
	ops, err := db.Ops()
	if err != nil {
		return State{}, err
	}
	now := s.now()
	st := State{Connected: s.connected, Online: s.connected && s.checked && s.failure == nil,
		Expired: errors.Is(s.failure, acta.ErrKeyRefused), Waiting: ops, Mode: s.known.Mode, who: s.who, unsure: s.who == nil}
	if s.failure != nil {
		st.Error = s.failure.Error()
	}
	if s.connected && s.who != nil {
		st.CanBook, st.CanClock = s.who.CanBook(), s.who.May(acta.RightClock)
	}
	st.Timer, st.Elsewhere = s.known.timer()
	st.Clock = s.known.clock(now)
	for _, op := range ops {
		apply(&st, op, now)
	}
	if c := st.Clock; c != nil && c.In && c.Since < midnight(now).UnixMilli() {
		c.In, c.Unresolved = false, true // never ended; a new day begins without it
	}
	entries, _, err := s.cached(now, now)
	if err != nil {
		return st, err
	}
	for _, e := range append(entries, waitingEntries(ops)...) {
		if e.Start < midnight(now).UnixMilli() {
			continue
		}
		st.BookedMs += e.End - e.Start
		st.LastEnd = max(st.LastEnd, e.End)
	}
	st.Recent = recentWith(ops, s.recent)
	return st, nil
}

func (k known) timer() (t *Timer, elsewhere bool) {
	from := k.Timer
	if !from.Running {
		return nil, false
	}
	if !from.Here {
		return nil, true
	}
	t = &Timer{Task: Task{from.ProjectID, from.Project, deref(from.ActivityID), deref(from.Activity), from.Description},
		Start: from.Since.UnixMilli(), From: from.Since.UnixMilli(), Paused: from.State == "paused"}
	if from.ElapsedSec != nil {
		t.ElapsedMs = *from.ElapsedSec * 1000
		t.From = max(t.Start, k.At-t.ElapsedMs)
		if t.From-t.Start < 2000 {
			t.From = t.Start // no pause, only rounding
		}
	}
	return t, false
}

func (k known) clock(now time.Time) *Clock {
	if k.Mode != "clock" || k.Clock == nil {
		return nil
	}
	c := &Clock{Unresolved: k.Clock.Unresolved}
	today := midnight(now)
	for _, p := range k.Clock.Sessions {
		switch {
		case p.End == nil:
			c.In, c.Since = true, p.Start.UnixMilli()
		case !p.Start.Before(today): // not of the day before, when nobody asked since
			c.DoneMs += p.End.Sub(p.Start).Milliseconds()
		}
	}
	return c
}

// apply puts an op that waits on top of what ActaTempus said.
func apply(st *State, op db.Op, now time.Time) {
	switch op.Kind {
	case db.OpStart:
		st.Timer = &Timer{Task: taskOf(op), Start: op.Start, From: op.Start, Problem: op.Problem, op: &op}
	case db.OpStop:
		if op.Problem == "" {
			st.Timer = nil
		} else if st.Timer != nil {
			st.Timer.Problem, st.Timer.stop = op.Problem, &op
		}
	case db.OpText:
		if st.Timer != nil && op.Problem == "" {
			st.Timer.Description = op.Description
		}
	case db.OpClockIn:
		if st.Clock != nil && op.Problem == "" {
			st.Clock.Unresolved = st.Clock.Unresolved || st.Clock.In
			st.Clock.In, st.Clock.Since = true, op.Start
		}
	case db.OpClockOut:
		if st.Clock != nil && st.Clock.In && op.Problem == "" {
			st.Clock.In = false
			if from := max(st.Clock.Since, midnight(now).UnixMilli()); op.Start > from {
				st.Clock.DoneMs += op.Start - from
			}
		}
	}
}

func taskOf(op db.Op) Task {
	return Task{op.ProjectID, op.Project, op.ActivityID, op.Activity, op.Description}
}

// Entry is a booked stretch of time, or one that will be.
type Entry struct {
	Task
	ID       string
	Customer string
	Start    int64
	End      int64
	// Waiting is the op that has yet to book it, or 0.
	Waiting int64
	Problem string
}

func waitingEntries(ops []db.Op) (out []Entry) {
	for _, op := range ops {
		if op.Kind == db.OpEntry || (op.Kind == db.OpStop && op.Problem == "") {
			out = append(out, Entry{Task: taskOf(op), ID: fmt.Sprintf("op%d", op.ID), Start: op.Start, End: op.End,
				Waiting: op.ID, Problem: op.Problem})
		}
	}
	return
}

func entryOf(e acta.Entry) Entry {
	return Entry{Task: Task{e.ProjectID, e.Project, deref(e.ActivityID), deref(e.Activity), e.Description},
		ID: e.ID, Customer: deref(e.Customer), Start: e.Start.UnixMilli(), End: e.End.UnixMilli()}
}

// cached returns the entries from one day to another as last seen. missing: at
// least one day was never fetched. It runs under the lock.
func (s *Service) cached(from, to time.Time) (out []Entry, missing bool, err error) {
	for day := midnight(from); !day.After(to); day = day.AddDate(0, 0, 1) {
		var list []acta.Entry
		ok, err := db.Recall(cacheDay+day.Format(db.DayLayout), &list)
		if err != nil {
			return nil, false, err
		}
		missing = missing || !ok
		for _, e := range list {
			out = append(out, entryOf(e))
		}
	}
	return out, missing, nil
}

// HistoryDays is how far back the entries are kept at hand. ActaTempus gives
// at most 43 days at once.
const HistoryDays = 42

// Past returns the entries of the last weeks as last seen, without asking
// ActaTempus.
func (s *Service) Past() ([]Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	entries, _, err := s.cached(now.AddDate(0, 0, -HistoryDays), now)
	return entries, err
}

// Days is a stretch of days.
type Days struct {
	Entries []Entry
	State   State
	// Live: ActaTempus answered just now. Else the entries are from the last
	// time, and Missing says that a day was never fetched.
	Live    bool
	Missing bool
}

// failedLately: after a failed call the pages do not wait for the next one.
const failedLately = 30 * time.Second

// Between returns the entries from one day to another, both counting, with
// those that wait and the state.
func (s *Service) Between(ctx context.Context, from, to time.Time) (Days, error) {
	s.ask()
	live, err := s.fetchDays(ctx, from, to)
	if err != nil {
		return Days{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := Days{Live: live}
	if out.State, err = s.state(); err != nil {
		return out, err
	}
	if out.Entries, out.Missing, err = s.cached(from, to); err != nil {
		return out, err
	}
	start, end := midnight(from).UnixMilli(), midnight(to).AddDate(0, 0, 1).UnixMilli()
	for _, e := range waitingEntries(out.State.Waiting) {
		if e.Start < end && e.End > start {
			out.Entries = append(out.Entries, e)
		}
	}
	sort.SliceStable(out.Entries, func(i, j int) bool { return out.Entries[i].Start < out.Entries[j].Start })
	return out, nil
}

func (s *Service) fetchDays(ctx context.Context, from, to time.Time) (live bool, err error) {
	s.mu.Lock()
	err = s.load()
	skip := !s.connected || (s.failure != nil && s.now().Sub(s.failedAt) < failedLately)
	s.mu.Unlock()
	if err != nil || skip {
		return false, err
	}
	c, err := s.client()
	if err != nil {
		return false, nil // the state says why
	}
	list, err := c.Entries(ctx, from.Format(db.DayLayout), to.Format(db.DayLayout))
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		s.failed(err)
		return false, nil
	}
	return true, s.keepDays(from, to, list)
}

// keepDays remembers all entries from one day to another. It runs under the
// lock.
func (s *Service) keepDays(from, to time.Time, list []acta.Entry) error {
	days := map[string][]acta.Entry{}
	for _, e := range list {
		day := e.Start.Local().Format(db.DayLayout)
		days[day] = append(days[day], e)
	}
	for day := midnight(from); !day.After(to); day = day.AddDate(0, 0, 1) {
		name := day.Format(db.DayLayout)
		if days[name] == nil {
			days[name] = []acta.Entry{}
		}
		if err := db.Remember(cacheDay+name, days[name]); err != nil {
			return err
		}
	}
	return nil
}

// addEntry puts a fresh entry to its day. It runs under the lock.
func (s *Service) addEntry(e acta.Entry) error {
	name := cacheDay + e.Start.Local().Format(db.DayLayout)
	var list []acta.Entry
	if ok, err := db.Recall(name, &list); err != nil || !ok {
		return err
	}
	return db.Remember(name, append(list, e))
}

const (
	recentDays = 14
	recentMax  = 6
)

// findRecent collects what the person worked on lately. It runs under the
// lock.
func (s *Service) findRecent() error {
	now := s.now()
	entries, _, err := s.cached(now.AddDate(0, 0, 1-recentDays), now)
	if err != nil {
		return err
	}
	s.recent = nil
	for i := len(entries) - 1; i >= 0; i-- {
		s.recent = append(s.recent, entries[i].Task)
	}
	return nil
}

// recentWith returns the last few tasks, each project and activity once with
// its last text; what waits is the newest.
func recentWith(ops []db.Op, recent []Task) []Task {
	var all []Task
	for i := len(ops) - 1; i >= 0; i-- {
		if ops[i].ProjectID != "" {
			all = append(all, taskOf(ops[i]))
		}
	}
	out := []Task{}
	seen := map[[2]string]bool{}
	for _, t := range append(all, recent...) {
		if key := [2]string{t.ProjectID, t.ActivityID}; !seen[key] && len(out) < recentMax {
			seen[key] = true
			out = append(out, t)
		}
	}
	return out
}

func midnight(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
