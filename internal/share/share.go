// Package share answers the agents of the person: one that is connected to
// ActaTempus may ask what this computer recorded on a day, to book it better.
// For that the program keeps a request open at ActaTempus, but only while the
// person allows it.
package share

import (
	"context"
	"errors"
	"math"
	"math/rand/v2"
	"strings"
	"sync"
	"time"
	"unicode"

	"screen-dvr/internal/acta"
	"screen-dvr/internal/blocks"
	"screen-dvr/internal/db"
	"screen-dvr/internal/eventlog"
	"screen-dvr/internal/recorded"
)

// ErrOff says that the person does not allow it.
var ErrOff = errors.New("Agenten dürfen den Tag nicht lesen.")

const (
	// cacheLast keeps who read last.
	cacheLast = "share"
	// logEvery: an agent that asks again and again fills no Protokoll.
	logEvery = time.Minute
	// maxLater bounds how long a server can send the program away.
	maxLater = time.Hour
)

// Service is the open request and what became of it.
type Service struct {
	client func() (*acta.Client, error)
	// The pauses after failures: they grow from first to longest.
	first, longest time.Duration

	mu      sync.Mutex
	again   context.CancelFunc // ends the round that goes on
	problem string
	logged  map[string]time.Time
}

// New returns the service. client makes a client from address and key while
// the person allows the reading. Otherwise it says ErrOff, or acta.ErrNoKey.
func New(client func() (*acta.Client, error)) *Service {
	return &Service{client: client, first: 5 * time.Second, longest: 5 * time.Minute, logged: map[string]time.Time{}}
}

// Reading is an agent that got a day.
type Reading struct {
	At  int64  `json:"at"`
	By  string `json:"by"`
	Day string `json:"day"`
}

// State is what the person sees of it.
type State struct {
	Last *Reading `json:"last"`
	// Problem says why no question arrives.
	Problem string `json:"problem"`
}

// State returns the state.
func (s *Service) State() (State, error) {
	var last Reading
	ok, err := db.Recall(cacheLast, &last)
	s.mu.Lock()
	defer s.mu.Unlock()
	st := State{Problem: s.problem}
	if ok {
		st.Last = &last
	}
	return st, err
}

// Forget drops who read last: that belongs to a connection.
func (s *Service) Forget() error { return db.Forget(cacheLast) }

// Run waits for questions until ctx ends, as long as client gives a client.
func (s *Service) Run(ctx context.Context) {
	for ctx.Err() == nil {
		round, cancel := context.WithCancel(ctx)
		s.mu.Lock()
		s.again, s.problem = cancel, ""
		s.mu.Unlock()
		s.listen(round)
		<-round.Done()
		cancel()
	}
}

// Changed ends what goes on and starts over: with another permission, address
// or key.
func (s *Service) Changed() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.again != nil {
		s.again()
	}
}

// listen returns when ctx ends or nothing can come until something changes.
func (s *Service) listen(ctx context.Context) {
	for failed := 0; ; {
		began := time.Now()
		asked, err := s.serve(ctx)
		if ctx.Err() != nil || errors.Is(err, ErrOff) || errors.Is(err, acta.ErrNoKey) {
			return
		}
		s.note(err)
		if errors.Is(err, acta.ErrKeyRefused) {
			return
		}
		var pause time.Duration
		if err != nil {
			pause = s.pause(failed, err)
			failed++
		} else {
			failed = 0
			if !asked {
				// A server that does not hold the request must not be asked nonstop.
				pause = s.first - time.Since(began)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(pause):
		}
	}
}

func (s *Service) note(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.problem = ""
	if err != nil {
		s.problem = err.Error()
	}
}

// pause is how long to rest after some failures in a row and err. It is never
// quite the same, so not every program comes back at once after a restart of
// the server.
func (s *Service) pause(before int, err error) time.Duration {
	d := s.longest
	if before < 10 && !errors.Is(err, acta.ErrNoQuestions) {
		d = min(d, s.first<<before)
	}
	d += rand.N(d/4 + 1)
	var later *acta.Later
	if errors.As(err, &later) {
		d = max(d, min(later.Pause, maxLater))
	}
	return d
}

// serve waits for one question and answers it. asked is false when none came.
// The answer goes where the question came from.
func (s *Service) serve(ctx context.Context) (asked bool, err error) {
	c, err := s.client()
	if err != nil {
		return false, err
	}
	q, err := c.NextQuestion(ctx)
	if err != nil || q == nil {
		return false, err
	}
	s.note(nil)
	by, day := line(q.By, "Ein Agent"), line(q.Day, "?")
	if from, _, err := db.DayRange(q.Day); err == nil {
		day = from.Format("02.01.2006")
	}
	answer := acta.DayAnswer{ID: q.ID}
	if answer.Blocks, err = read(q.Day, time.Now()); err != nil {
		answer.Error = acta.DayFailed
		s.log(by, day, "„%s“ hat nach dem %s gefragt, der ließ sich nicht lesen: %v", by, day, err)
	} else if len(answer.Blocks) == 0 {
		answer.Error = acta.DayEmpty
	}
	switch err := c.Answer(ctx, answer); {
	case errors.Is(err, acta.ErrTooLate):
		return true, nil
	case err != nil:
		s.log(by, day, "„%s“ hat nach dem %s gefragt, die Antwort brach ab: %v", by, day, err)
		return true, err
	}
	switch answer.Error {
	case acta.DayEmpty:
		s.log(by, day, "„%s“ hat nach dem %s gefragt, da ist nichts aufgezeichnet", by, day)
	case "":
		s.log(by, day, "„%s“ hat den %s gelesen", by, day)
		return true, db.Remember(cacheLast, Reading{time.Now().UnixMilli(), by, q.Day})
	}
	return true, nil
}

// read returns the blocks of the whole day, booked or not, without what is private.
func read(day string, now time.Time) ([]acta.DayBlock, error) {
	from, to, err := db.DayRange(day)
	if err != nil {
		return nil, errors.New("diesen Tag gibt es nicht")
	}
	rec, err := recorded.Between(from, to)
	if err != nil {
		return nil, err
	}
	var out []acta.DayBlock
	for _, b := range rec.Public().Blocks(nil, now) {
		out = append(out, shape(b))
	}
	return out, nil
}

func shape(b blocks.Block) acta.DayBlock {
	out := acta.DayBlock{Start: b.Start, End: b.End, Topic: b.Topic, Minutes: minutes(b.Active), Windows: []acta.DayWindow{}}
	if r := b.Rule; r != nil {
		out.ProjectID, out.Project, out.ActivityID, out.Description = r.ProjectID, r.Project, r.ActivityID, r.Description
	}
	for _, p := range b.Parts {
		// A glance at a window says nothing about the work.
		if n := minutes(time.Duration(p.Seconds) * time.Second); n > 0 {
			out.Windows = append(out.Windows, acta.DayWindow{Program: blocks.ProgramName(p.Process), Title: p.Title, Minutes: n})
		}
	}
	return out
}

func minutes(d time.Duration) int { return int(math.Round(d.Minutes())) }

// line makes one short line of a text from outside.
func line(text, empty string) string {
	text = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if !unicode.IsGraphic(r) {
			return ' '
		}
		return r
	}, text)), " ")
	if r := []rune(text); len(r) > 80 {
		text = string(r[:80]) + "…"
	}
	if text == "" {
		return empty
	}
	return text
}

func (s *Service) log(by, day, format string, args ...any) {
	s.mu.Lock()
	now := time.Now()
	for key, at := range s.logged {
		if now.Sub(at) >= logEvery {
			delete(s.logged, key)
		}
	}
	key := by + "\n" + day
	_, just := s.logged[key]
	if !just {
		s.logged[key] = now
	}
	s.mu.Unlock()
	if !just {
		eventlog.Add(format, args...)
	}
}
