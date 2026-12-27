// Package clock steers the person's time in ActaTempus: the timer, the
// Stempeluhr and entries. What is done here goes into an outbox first and to
// ActaTempus right after, in order. So it also works without a connection:
// then it goes there as soon as there is one again.
package clock

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"

	"screen-dvr/internal/acta"
	"screen-dvr/internal/db"
	"screen-dvr/internal/eventlog"
)

const (
	// every is how often the state is fetched: a timer can also be started and
	// stopped in the browser.
	every = time.Minute
	// callTimeout bounds one round of calls.
	callTimeout = 25 * time.Second
	// whoLasts: the rights of a key change rarely.
	whoLasts = 10 * time.Minute
	// maxBack is how far back ActaTempus lets a timer start.
	maxBack = 24 * time.Hour
	// minEntry is the shortest entry ActaTempus takes.
	minEntry = time.Minute
	// keepDays is how long a day is kept for the time without a connection.
	keepDays = 60
)

// Names in the cache.
const (
	cacheNow      = "now"
	cacheIdentity = "identity"
	cacheWho      = "who"
	cacheDay      = "day:" // and the day
)

// Invalid is a wish that cannot be fulfilled; the text is for the person.
type Invalid string

func (e Invalid) Error() string { return string(e) }

// Service is the clock.
type Service struct {
	client func() (*acta.Client, error)
	// Booked runs after an entry of the outbox was booked with pictures.
	Booked func(ctx context.Context, op db.Op, entryID string)

	now  func() time.Time
	kick chan struct{}
	// sending: one round of calls at a time.
	sending sync.Mutex

	mu        sync.Mutex // guards the outbox and what follows
	loaded    bool
	known     known
	who       *acta.Who
	whoAt     time.Time
	recent    []Task
	history   string // the day on which the days before were fetched
	inFlight  int64  // the op that is being sent
	connected bool   // there is an address and a key
	checked   bool   // ActaTempus was asked since the start
	failure   error  // of the last call
	failedAt  time.Time
	listeners []func(State)
}

// known is what ActaTempus said last about today.
type known struct {
	Day   string      `json:"day"`
	At    int64       `json:"at"`
	Timer acta.Timer  `json:"timer"`
	Mode  string      `json:"mode"`
	Clock *acta.Clock `json:"clock"`
}

// New returns the clock. client makes a client from address and key, or says
// acta.ErrNoKey.
func New(client func() (*acta.Client, error)) *Service {
	return &Service{client: client, now: time.Now, kick: make(chan struct{}, 1)}
}

// OnChange registers fn to run when the state may have changed.
func (s *Service) OnChange(fn func(State)) {
	s.mu.Lock()
	s.listeners = append(s.listeners, fn)
	s.mu.Unlock()
}

// Run keeps the state fresh and the outbox empty until ctx ends.
func (s *Service) Run(ctx context.Context) {
	for {
		round, cancel := context.WithTimeout(ctx, callTimeout)
		s.Sync(round)
		cancel()
		select {
		case <-ctx.Done():
			return
		case <-s.kick:
		case <-time.After(every):
		}
	}
}

// SyncWithin brings the outbox to ActaTempus and waits for it at most d. The
// round goes on after that.
func (s *Service) SyncWithin(d time.Duration) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		defer cancel()
		s.Sync(ctx)
	}()
	select {
	case <-done:
	case <-time.After(d):
	}
}

func (s *Service) kickRun() {
	select {
	case s.kick <- struct{}{}:
	default:
	}
}

// Works notes that ActaTempus answered to a call made elsewhere, so the next
// page asks it again, and fetches the state.
func (s *Service) Works() {
	s.mu.Lock()
	s.failure = nil
	s.mu.Unlock()
	s.kickRun()
}

// ask fetches the state when nothing was ever heard with this key, as right
// after the first start.
func (s *Service) ask() {
	s.mu.Lock()
	unheard := s.load() == nil && s.connected && s.who == nil && s.failure == nil
	s.mu.Unlock()
	if unheard {
		s.SyncWithin(answerWait)
	}
}

// Task is what time goes to.
type Task struct {
	ProjectID   string `json:"projectId"`
	Project     string `json:"project"`
	ActivityID  string `json:"activityId"`
	Activity    string `json:"activity"`
	Description string `json:"description"`
}

func second(t time.Time) time.Time { return time.Unix(t.Unix(), 0) }

// Start starts the timer at a time, or now when it is zero. A timer that runs
// ends there.
func (s *Service) Start(task Task, at time.Time) error {
	return s.do(true, func(st State) ([]int64, error) {
		now := second(s.now())
		if at.IsZero() {
			at = now
		}
		at = second(at)
		switch {
		case !st.CanBook:
			return nil, s.cannot(st, "Der API-Schlüssel darf nicht buchen.")
		case task.ProjectID == "":
			return nil, Invalid("Bitte ein Projekt wählen.")
		case at.After(now):
			return nil, Invalid("Der Beginn liegt in der Zukunft.")
		case now.Sub(at) > maxBack:
			return nil, Invalid("Der Beginn darf höchstens 24 Stunden zurückliegen.")
		case st.Elsewhere:
			return nil, Invalid("In einer anderen Organisation läuft schon eine Uhr. Bitte zuerst dort anhalten.")
		}
		var ids []int64
		if t := st.Timer; t != nil {
			if t.ProjectID == task.ProjectID && t.ActivityID == task.ActivityID && t.Description == task.Description {
				return nil, Invalid("Die Uhr läuft schon darauf.")
			}
			if !at.After(time.UnixMilli(t.Start)) {
				return nil, Invalid("Der Beginn liegt vor dem Beginn der laufenden Uhr.")
			}
			if _, err := s.stop(t, at); err != nil && !errors.Is(err, ErrShort) {
				return nil, err
			}
		}
		id, err := db.AddOp(db.Op{RequestID: uuid.NewString(), Kind: db.OpStart, Start: at.UnixMilli(),
			ProjectID: task.ProjectID, Project: task.Project, ActivityID: task.ActivityID, Activity: task.Activity,
			Description: task.Description})
		return append(ids, id), err
	})
}

// ErrShort: the timer ran for less than a minute and nobody but this program
// knew it. There is nothing to book.
var ErrShort = Invalid("Unter einer Minute wird nichts gebucht.")

// Stop stops the timer at a time, or now when it is zero, and books it.
func (s *Service) Stop(at time.Time) error {
	return s.do(false, func(st State) ([]int64, error) {
		if st.Timer == nil {
			return nil, Invalid("Es läuft keine Uhr.")
		}
		now := second(s.now())
		if at.IsZero() {
			at = now
		}
		if at.After(now.Add(time.Second)) {
			return nil, Invalid("Das Ende liegt in der Zukunft.")
		}
		_, err := s.stop(st.Timer, second(at))
		return nil, err
	})
}

// stop runs under the lock.
func (s *Service) stop(t *Timer, at time.Time) (int64, error) {
	start := time.UnixMilli(t.Start)
	if at.Before(start) {
		return 0, Invalid("Das Ende liegt vor dem Beginn der Uhr.")
	}
	if at.Equal(start) {
		at = at.Add(time.Second)
	}
	if t.op != nil && settled(*t.op) {
		// ActaTempus does not know that it ever ran: it is a plain entry.
		op := *t.op
		if at.Sub(start) < minEntry {
			if err := db.DeleteOp(op.ID); err != nil {
				return 0, err
			}
			return 0, ErrShort
		}
		op.Kind, op.End, op.RequestID, op.Problem, op.Tried = db.OpEntry, at.UnixMilli(), uuid.NewString(), "", false
		return op.ID, db.UpdateOp(op)
	}
	if t.stop != nil {
		// Another end for a stop that ActaTempus refused.
		op := *t.stop
		op.End, op.RequestID, op.Problem, op.Tried = at.UnixMilli(), uuid.NewString(), "", false
		return op.ID, db.UpdateOp(op)
	}
	return db.AddOp(db.Op{RequestID: uuid.NewString(), Kind: db.OpStop, Start: t.Start, End: at.UnixMilli(),
		ProjectID: t.ProjectID, Project: t.Project, ActivityID: t.ActivityID, Activity: t.Activity,
		Description: t.Description})
}

// settled: the op is surely not in ActaTempus, and nothing is under way.
func settled(op db.Op) bool { return !op.Tried || op.Problem != "" }

// Describe replaces the text of the running timer.
func (s *Service) Describe(text string) error {
	return s.do(true, func(st State) ([]int64, error) {
		t := st.Timer
		if t == nil {
			return nil, Invalid("Es läuft keine Uhr.")
		}
		if t.op != nil && settled(*t.op) {
			op := *t.op
			op.Description = text
			return nil, db.UpdateOp(op)
		}
		for _, op := range st.Waiting {
			if op.Kind == db.OpText && op.Start == t.Start && !op.Tried {
				op.Description, op.Problem = text, ""
				return []int64{op.ID}, db.UpdateOp(op)
			}
		}
		id, err := db.AddOp(db.Op{RequestID: uuid.NewString(), Kind: db.OpText, Start: t.Start, Description: text})
		return []int64{id}, err
	})
}

// ClockIn stamps in now.
func (s *Service) ClockIn() error { return s.stamp(db.OpClockIn) }

// ClockOut stamps out now. A running timer ends with it, as in ActaTempus.
func (s *Service) ClockOut() error { return s.stamp(db.OpClockOut) }

func (s *Service) stamp(kind db.OpKind) error {
	return s.do(true, func(st State) ([]int64, error) {
		at := second(s.now())
		switch {
		case !st.CanClock:
			return nil, s.cannot(st, "Der API-Schlüssel darf nicht stempeln. In ActaTempus unter Profil → API-Schlüssel lässt sich das Recht „Stempeln“ dazugeben.")
		case st.Clock == nil:
			return nil, Invalid("Deine Arbeitszeit kommt aus den Zeiteinträgen, nicht aus der Stempeluhr.")
		case kind == db.OpClockIn && st.Clock.In:
			return nil, Invalid("Du bist schon eingestempelt.")
		case kind == db.OpClockOut && !st.Clock.In:
			return nil, Invalid("Du bist nicht eingestempelt.")
		}
		if kind == db.OpClockOut && st.Timer != nil {
			if _, err := s.stop(st.Timer, at); err != nil && !errors.Is(err, ErrShort) {
				return nil, err
			}
		}
		id, err := db.AddOp(db.Op{RequestID: uuid.NewString(), Kind: kind, Start: at.UnixMilli()})
		return []int64{id}, err
	})
}

// Book books a stretch of time. requestID makes a repeated wish the same one.
// It returns the entry, or "" when the booking waits for a connection.
func (s *Service) Book(requestID string, task Task, start, end time.Time, pictures bool) (string, error) {
	err := s.do(true, func(st State) ([]int64, error) {
		start, end := second(start), second(end)
		switch {
		case !st.CanBook:
			return nil, s.cannot(st, "Der API-Schlüssel darf nicht buchen.")
		case task.ProjectID == "":
			return nil, Invalid("Bitte ein Projekt wählen.")
		case end.Sub(start) < minEntry:
			return nil, Invalid("Ein Eintrag dauert mindestens eine Minute.")
		case end.After(s.now().Add(time.Minute)):
			return nil, Invalid("Das Ende liegt in der Zukunft.")
		}
		for _, op := range st.Waiting {
			if op.RequestID == requestID {
				return []int64{op.ID}, nil // it is on its way
			}
		}
		if done, err := db.EntryOfRequest(requestID); err != nil || done != "" {
			return nil, err
		}
		if !st.Online {
			// ActaTempus decides; until then what is known here has to do.
			if err := s.free(st, start, end); err != nil {
				return nil, err
			}
		}
		id, err := db.AddOp(db.Op{RequestID: requestID, Kind: db.OpEntry, Start: start.UnixMilli(), End: end.UnixMilli(),
			ProjectID: task.ProjectID, Project: task.Project, ActivityID: task.ActivityID, Activity: task.Activity,
			Description: task.Description})
		return []int64{id}, err
	})
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	entryID, err := db.EntryOfRequest(requestID)
	if err != nil || entryID != "" {
		return entryID, err
	}
	if pictures {
		// Only now: with an answer in time the page sends them itself.
		err = s.change(requestID, func(op *db.Op) { op.Pictures = true })
	}
	return "", err
}

// free refuses a stretch in which something is booked already.
func (s *Service) free(st State, start, end time.Time) error {
	entries, _, err := s.cached(start, end)
	if err != nil {
		return err
	}
	entries = append(entries, waitingEntries(st.Waiting)...)
	if st.Timer != nil {
		entries = append(entries, Entry{Task: st.Timer.Task, Start: st.Timer.Start, End: s.now().UnixMilli()})
	}
	for _, e := range entries {
		if start.UnixMilli() < e.End && end.UnixMilli() > e.Start {
			return Invalid(fmt.Sprintf("In dieser Zeit ist schon %s gebucht (%s–%s).", e.Project,
				time.UnixMilli(e.Start).Format("15:04"), time.UnixMilli(e.End).Format("15:04")))
		}
	}
	return nil
}

// change runs under the lock.
func (s *Service) change(requestID string, fn func(*db.Op)) error {
	ops, err := db.Ops()
	if err != nil {
		return err
	}
	for _, op := range ops {
		if op.RequestID == requestID {
			fn(&op)
			return db.UpdateOp(op)
		}
	}
	return nil
}

// Retry sends what waits again, corrected by fn if that is not nil. Only what
// is surely not in ActaTempus can be corrected.
func (s *Service) Retry(id int64, fn func(*db.Op)) error {
	return s.do(false, func(State) ([]int64, error) {
		op, err := s.settledOp(id)
		if err != nil {
			return nil, err
		}
		if fn != nil {
			if op.Kind != db.OpEntry {
				return nil, Invalid("Nur eine Buchung lässt sich ändern.")
			}
			fn(&op)
			if op.ProjectID == "" || op.End-op.Start < minEntry.Milliseconds() {
				return nil, Invalid("Ein Eintrag braucht ein Projekt und mindestens eine Minute.")
			}
		}
		op.RequestID, op.Problem, op.Tried = uuid.NewString(), "", false
		return nil, db.UpdateOp(op)
	})
}

// Discard forgets what waits. The time is not booked then.
func (s *Service) Discard(id int64) error {
	return s.do(false, func(State) ([]int64, error) {
		op, ok, err := db.GetOp(id)
		if err != nil || !ok {
			return nil, err
		}
		if id == s.inFlight {
			return nil, Invalid("Das wird gerade übertragen.")
		}
		eventlog.Add("Verworfen: %s", describe(op))
		return nil, db.DeleteOp(id)
	})
}

func (s *Service) settledOp(id int64) (db.Op, error) {
	op, ok, err := db.GetOp(id)
	switch {
	case err != nil:
		return op, err
	case !ok:
		return op, Invalid("Das ist inzwischen in ActaTempus.")
	case !settled(op):
		return op, Invalid("Das wird gerade übertragen. Bitte warten, bis ActaTempus wieder erreichbar ist.")
	}
	return op, nil
}

// cannot says why nothing can be done: the right, or no connection at all.
func (s *Service) cannot(st State, right string) error {
	if !st.Connected {
		return Invalid("Bitte zuerst mit ActaTempus verbinden.")
	}
	if st.unsure {
		return Invalid("Diese Verbindung hat noch nie geklappt: " + st.Error)
	}
	return Invalid(right)
}

// answerWait is how long a person waits for the answer of ActaTempus before
// the wish counts as waiting.
const answerWait = 5 * time.Second

// do changes the outbox under the lock and brings it to ActaTempus. What
// ActaTempus refuses at once is dropped again when undo is set, and the
// refusal returned: the person is still looking at it.
func (s *Service) do(undo bool, change func(State) ([]int64, error)) error {
	s.ask()
	s.mu.Lock()
	st, err := s.state()
	var ids []int64
	if err == nil {
		ids, err = change(st)
	}
	s.mu.Unlock()
	s.tell()
	if err != nil {
		return err
	}
	s.SyncWithin(answerWait)
	if !undo {
		return nil
	}
	s.mu.Lock()
	defer s.tell()
	defer s.mu.Unlock()
	for _, id := range ids {
		op, ok, err := db.GetOp(id)
		if err != nil {
			return err
		}
		if ok && op.Problem != "" {
			if err := db.DeleteOp(id); err != nil {
				return err
			}
			return &acta.Refusal{Reason: "refused", Message: op.Problem}
		}
	}
	return nil
}

func (s *Service) tell() {
	s.mu.Lock()
	st, err := s.state()
	fns := s.listeners
	s.mu.Unlock()
	if err != nil {
		eventlog.Add("Uhr: %v", err)
		return
	}
	for _, fn := range fns {
		fn(st)
	}
}
