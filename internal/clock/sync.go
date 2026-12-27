package clock

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"screen-dvr/internal/acta"
	"screen-dvr/internal/db"
	"screen-dvr/internal/eventlog"
)

// maxRound bounds one round, should an op ever go in circles.
const maxRound = 500

// Sync sends what waits, in order, and fetches the state.
func (s *Service) Sync(ctx context.Context) {
	s.sending.Lock()
	defer s.sending.Unlock()
	defer s.tell()
	err := s.round(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.connected = !errors.Is(err, acta.ErrNoKey)
	if err != nil && s.connected {
		s.failed(err)
		return
	}
	s.failure, s.checked = nil, s.connected
}

// failed notes a call that did not work. It runs under the lock.
func (s *Service) failed(err error) {
	if s.failure == nil {
		eventlog.Add("ActaTempus: %v", err)
	}
	s.failure, s.failedAt, s.checked = err, s.now(), true
}

func (s *Service) round(ctx context.Context) error {
	c, err := s.client()
	if err != nil {
		return err
	}
	s.mu.Lock()
	err = s.load()
	known := s.who != nil && s.now().Sub(s.whoAt) < whoLasts
	s.mu.Unlock()
	if err != nil {
		return err
	}
	if !known {
		who, err := c.WhoAmI(ctx)
		if err != nil {
			return err
		}
		if err := s.Connect(c, who); err != nil {
			return err
		}
	}
	for range maxRound {
		op, ok, err := s.next()
		if err != nil {
			return err
		}
		if !ok {
			break
		}
		if err := s.send(ctx, c, op); err != nil {
			var no *acta.Refusal
			if errors.As(err, &no) {
				// The key may not, or not today: the state is still of use.
				if err := s.refresh(ctx, c); err != nil {
					return err
				}
			}
			return err
		}
	}
	return s.refresh(ctx, c)
}

// Connect takes note of who the key belongs to. What waits is for one person
// in one organisation; it never goes to another.
func (s *Service) Connect(c *acta.Client, who acta.Who) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.load(); err != nil {
		return err
	}
	now := identity(c, who)
	var before []string
	if _, err := db.Recall(cacheIdentity, &before); err != nil {
		return err
	}
	if len(before) == len(now) && !slices.Equal(before, now) {
		ops, err := db.Ops()
		if err != nil {
			return err
		}
		if len(ops) > 0 {
			return Invalid(fmt.Sprintf("Es warten noch %d Buchungen für %s bei %s. Bitte zuerst übertragen oder verwerfen.",
				len(ops), before[2], before[0]))
		}
		if err := s.forget(); err != nil {
			return err
		}
	}
	if err := db.Remember(cacheIdentity, now); err != nil {
		return err
	}
	s.who, s.whoAt, s.connected = &who, s.now(), true
	return db.Remember(cacheWho, who)
}

func identity(c *acta.Client, who acta.Who) []string {
	return []string{c.Endpoint(), who.Person.Name, who.Organisation.Name}
}

// Knows reports whether the last connection was to the same server, person and
// organisation.
func (s *Service) Knows(c *acta.Client, who acta.Who) (bool, error) {
	var before []string
	_, err := db.Recall(cacheIdentity, &before)
	return slices.Equal(before, identity(c, who)), err
}

// Moved notes that the server of the last connection is now called what c
// calls, so what waits for it can go there.
func (s *Service) Moved(c *acta.Client) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var who []string
	if ok, err := db.Recall(cacheIdentity, &who); err != nil || !ok || len(who) == 0 {
		return err
	}
	who[0] = c.Endpoint()
	return db.Remember(cacheIdentity, who)
}

// Disconnect forgets what ActaTempus said. What waits stays for the next
// connection.
func (s *Service) Disconnect() error {
	s.mu.Lock()
	err := s.forget()
	s.connected, s.failure = false, nil
	s.mu.Unlock()
	s.tell()
	return err
}

func (s *Service) forget() error {
	s.known, s.who, s.recent, s.history = known{}, nil, nil, ""
	return errors.Join(db.Forget(cacheNow), db.Forget(cacheWho), db.Forget(cacheDay))
}

// next returns the first op that can go.
func (s *Service) next() (db.Op, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ops, err := db.Ops()
	for _, op := range ops {
		if op.Problem == "" {
			return op, true, nil
		}
	}
	return db.Op{}, false, err
}

// send brings one op to ActaTempus. An error means that it and the rest have
// to wait; nil that the outbox changed.
func (s *Service) send(ctx context.Context, c *acta.Client, op db.Op) error {
	if (op.Kind == db.OpStop || op.Kind == db.OpText) && !op.Tried {
		day, err := c.Day(ctx, s.now().Format(db.DayLayout))
		if err != nil {
			return err
		}
		if !matches(day.Timer, op) {
			return s.moot(op)
		}
		op.Version = day.Timer.Version
	}
	ok, err := s.claim(&op)
	if err != nil || !ok {
		return err
	}
	var done func() error // under the lock, after a yes
	start, end := time.UnixMilli(op.Start), time.UnixMilli(op.End)
	switch op.Kind {
	case db.OpEntry:
		var b acta.Booked
		b, err = c.Book(ctx, acta.NewEntry{RequestID: op.RequestID, Start: start, End: end,
			ProjectID: op.ProjectID, ActivityID: op.ActivityID, Description: op.Description})
		done = func() error { return s.booked(op, b) }
	case db.OpStart:
		var t acta.Timer
		t, err = c.StartTimer(ctx, acta.NewTimer{RequestID: op.RequestID, Start: start,
			ProjectID: op.ProjectID, ActivityID: op.ActivityID, Description: op.Description})
		done = func() error {
			s.setTimer(t)
			return restamp(op.Start, t.Since.UnixMilli())
		}
	case db.OpStop:
		var list []acta.Entry
		list, err = c.StopTimer(ctx, op.RequestID, op.Version, end)
		done = func() error {
			s.setTimer(acta.Timer{})
			for _, e := range list {
				if err := s.addEntry(e); err != nil {
					return err
				}
			}
			return nil
		}
	case db.OpText:
		var t acta.Timer
		t, err = c.DescribeTimer(ctx, op.RequestID, op.Version, op.Description)
		done = func() error { s.setTimer(t); return nil }
	case db.OpClockIn, db.OpClockOut:
		stamp := c.ClockIn
		if op.Kind == db.OpClockOut {
			stamp = c.ClockOut
		}
		var day *acta.Clock
		day, err = stamp(ctx, op.RequestID, start)
		done = func() error { s.known.Clock = day; return nil }
	default:
		err = &acta.Refusal{Reason: "invalid", Message: "Diese Version kennt „" + string(op.Kind) + "“ nicht."}
	}
	return s.settle(op, err, done)
}

// matches: the timer of ActaTempus is the one that the op means. Its start may
// have been moved in the browser meanwhile.
func matches(t acta.Timer, op db.Op) bool {
	if !t.Running || !t.Here {
		return false
	}
	since := t.Since.UnixMilli()
	return since == op.Start || (op.Kind == db.OpStop && t.ProjectID == op.ProjectID && since < op.End)
}

// claim marks an op as under way. false: it changed since it was read.
func (s *Service) claim(op *db.Op) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now, ok, err := db.GetOp(op.ID)
	if err != nil || !ok || now.RequestID != op.RequestID || now.Kind != op.Kind || now.Problem != "" {
		return false, err
	}
	now.Version, now.Tried = op.Version, true
	*op = now
	s.inFlight = op.ID
	return true, db.UpdateOp(now)
}

// settle writes down what became of a call.
func (s *Service) settle(op db.Op, err error, done func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.inFlight = 0
	if err == nil {
		if err := done(); err != nil {
			return err
		}
		if err := db.DeleteOp(op.ID); err != nil {
			return err
		}
		eventlog.Add("ActaTempus: %s", describe(op))
		return db.Remember(cacheNow, s.known)
	}
	var no *acta.Refusal
	if !errors.As(err, &no) {
		if acta.Unsent(err) {
			op.Tried = false
			return errors.Join(err, db.UpdateOp(op))
		}
		// It may have arrived. The same request id finds out later.
		return err
	}
	timer := op.Kind == db.OpStop || op.Kind == db.OpText
	switch {
	case no.Reason == "limit" || no.Reason == "right":
		op.Tried = false
		return errors.Join(err, db.UpdateOp(op))
	case timer && no.Reason == "stale":
		// The timer changed in between; the refusal belongs to this request id.
		op.Tried, op.RequestID = false, uuid.NewString()
		return db.UpdateOp(op)
	case timer && no.Reason == "not_found":
		return s.gone(op)
	}
	op.Problem = no.Message
	if op.Problem == "" {
		op.Problem = "ActaTempus hat abgelehnt."
	}
	if op.Kind == db.OpStart {
		return refusedStart(op)
	}
	return db.UpdateOp(op)
}

// refusedStart: the timer never ran in ActaTempus. If it has been stopped here
// meanwhile, the time becomes a plain entry.
func refusedStart(op db.Op) error {
	ops, err := db.Ops()
	if err != nil {
		return err
	}
	for _, next := range ops {
		if next.ID <= op.ID || next.Start != op.Start {
			continue
		}
		switch next.Kind {
		case db.OpText:
			op.Description = next.Description
			if err := db.DeleteOp(next.ID); err != nil {
				return err
			}
		case db.OpStop:
			next.Kind, next.Description, next.Tried, next.Problem = db.OpEntry, op.Description, false, ""
			if next.End-next.Start < minEntry.Milliseconds() {
				return errors.Join(db.DeleteOp(op.ID), db.DeleteOp(next.ID))
			}
			return errors.Join(db.DeleteOp(op.ID), db.UpdateOp(next))
		}
	}
	return db.UpdateOp(op)
}

// moot: the timer that an op means no longer runs in ActaTempus.
func (s *Service) moot(op db.Op) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.gone(op)
}

func (s *Service) gone(op db.Op) error {
	eventlog.Add("Die Uhr lief in ActaTempus nicht mehr: %s", describe(op))
	return db.DeleteOp(op.ID)
}

// booked runs under the lock.
func (s *Service) booked(op db.Op, b acta.Booked) error {
	// Without the note it only cannot be taken back from here.
	if err := db.SaveBooking(db.Booking{RequestID: op.RequestID, Start: op.Start, End: op.End,
		Project: b.Entry.Project, Description: b.Entry.Description,
		EntryID: b.Entry.ID, OperationID: b.OperationID}); err != nil {
		eventlog.Add("Buchung nicht vermerkt: %v", err)
	}
	// The wish for the pictures may have come while the booking was under way.
	if now, ok, err := db.GetOp(op.ID); err == nil && ok && now.Pictures && s.Booked != nil {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()
			s.Booked(ctx, now, b.Entry.ID)
		}()
	}
	return s.addEntry(b.Entry)
}

func (s *Service) setTimer(t acta.Timer) {
	s.known.Timer, s.known.At = t, s.now().UnixMilli()
}

// restamp moves what follows a start to the time ActaTempus gave it: its clock
// may be a little behind.
func restamp(from, to int64) error {
	if from == to {
		return nil
	}
	ops, err := db.Ops()
	if err != nil {
		return err
	}
	for _, op := range ops {
		if op.Start != from || (op.Kind != db.OpStop && op.Kind != db.OpText) {
			continue
		}
		op.Start = to
		if op.Kind == db.OpStop && op.End <= to {
			op.End = to + 1000
		}
		if err := db.UpdateOp(op); err != nil {
			return err
		}
	}
	return nil
}

// refresh fetches today, and once a day the weeks before.
func (s *Service) refresh(ctx context.Context, c *acta.Client) error {
	now := s.now()
	today := now.Format(db.DayLayout)
	day, err := c.Day(ctx, today)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.known = known{Day: today, At: s.now().UnixMilli(), Timer: day.Timer, Mode: day.Worked.Mode, Clock: day.Clock}
	err = errors.Join(db.Remember(cacheNow, s.known), s.keepDays(now, now, day.Entries))
	old := s.history != today
	s.mu.Unlock()
	if err != nil {
		return err
	}
	if old {
		from, to := now.AddDate(0, 0, -HistoryDays), now.AddDate(0, 0, -1)
		list, err := c.Entries(ctx, from.Format(db.DayLayout), to.Format(db.DayLayout))
		if err != nil {
			return err
		}
		s.mu.Lock()
		err = errors.Join(s.keepDays(from, to, list),
			db.ForgetBefore(cacheDay, cacheDay+now.AddDate(0, 0, -keepDays).Format(db.DayLayout)))
		s.history = today
		s.mu.Unlock()
		if err != nil {
			return err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.findRecent()
}

// describe says for the log what an op does.
func describe(op db.Op) string {
	at := func(ms int64) string { return time.UnixMilli(ms).Format("02.01. 15:04") }
	switch op.Kind {
	case db.OpEntry:
		return fmt.Sprintf("Gebucht: %s, %s bis %s", op.Project, at(op.Start), at(op.End))
	case db.OpStart:
		return fmt.Sprintf("Uhr gestartet: %s, %s", op.Project, at(op.Start))
	case db.OpStop:
		return fmt.Sprintf("Uhr angehalten: %s, %s", op.Project, at(op.End))
	case db.OpText:
		return "Beschreibung der Uhr geändert"
	case db.OpClockIn:
		return "Eingestempelt, " + at(op.Start)
	case db.OpClockOut:
		return "Ausgestempelt, " + at(op.Start)
	}
	return string(op.Kind)
}
