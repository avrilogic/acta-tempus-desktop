// Package signin connects the program to ActaTempus in the browser of the
// person, so that nobody has to copy a key. ActaTempus asks there whether the
// program may connect, and the browser brings the answer to a port of this
// computer that is open only for that (RFC 8252).
package signin

import (
	"context"
	"errors"
	"sync"
	"time"

	"screen-dvr/internal/acta"
	"screen-dvr/internal/eventlog"
)

const (
	// limit is how long the answer may take: the person may have to find a
	// password first.
	limit = 10 * time.Minute
	// giveBackTimeout bounds the call for a key that nobody took.
	giveBackTimeout = 10 * time.Second
)

// Phase is how far a sign-in is.
type Phase string

// The phases. Waiting begins with the click, before the browser opens.
const (
	Idle    Phase = "idle"
	Waiting Phase = "waiting"
	Done    Phase = "done"
	Failed  Phase = "failed"
)

// State is what a page may know. Nothing in it helps to finish the sign-in.
type State struct {
	Phase Phase `json:"phase"`
	// Error says why it failed.
	Error string `json:"error"`
	// KeyOnly: this server only takes a key made by hand.
	KeyOnly bool `json:"keyOnly"`
	// Address leads to the page of ActaTempus. It is only there when the
	// browser did not open, or when the person had to ask for it again.
	Address string `json:"address"`
}

// Grant is a key that a person gave the program by signing in.
type Grant struct {
	// Asked is the address that was entered. It may only lead to Server.
	Asked  string
	Server string
	Key    string
}

// Service runs one sign-in at a time.
type Service struct {
	version string
	open    func(url string) error
	accept  func(ctx context.Context, g Grant) error
	limit   time.Duration

	mu      sync.Mutex
	state   State
	current *attempt
}

// New returns the service. open shows a page in the browser. accept takes a
// key into use; when it returns an error, the key goes back.
func New(version string, open func(url string) error, accept func(ctx context.Context, g Grant) error) *Service {
	return &Service{version: version, open: open, accept: accept, limit: limit, state: State{Phase: Idle}}
}

// State returns how far the sign-in is.
func (s *Service) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// Start opens the browser for signing in at an address. One that is under way
// ends.
func (s *Service) Start(address string) State {
	ctx, cancel := context.WithTimeout(context.Background(), s.limit)
	a := &attempt{ctx: ctx, cancel: cancel, accept: s.accept}
	s.begin(a)
	if err := a.listen(address, s.version); err != nil {
		cancel()
		s.end(a, err)
		return s.State()
	}
	go s.wait(a)
	return s.show(a, false)
}

// Reopen shows the page once more, for a person who closed it or never saw it.
func (s *Service) Reopen() State {
	s.mu.Lock()
	a := s.current
	s.mu.Unlock()
	if a == nil || !a.ready.Load() {
		return s.State()
	}
	return s.show(a, true)
}

// Cancel ends a sign-in and forgets how the last one went.
func (s *Service) Cancel() State {
	s.begin(nil)
	return s.State()
}

// begin puts a in place of the attempt before, which ends.
func (s *Service) begin(a *attempt) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current != nil {
		s.current.cancel()
	}
	s.current, s.state = a, State{Phase: Idle}
	if a != nil {
		s.state.Phase = Waiting
	}
}

// show opens the page in the browser. Windows does not say whether one really
// opened, so the second time the state also says where the page is.
func (s *Service) show(a *attempt, again bool) State {
	err := s.open(a.page)
	if err != nil {
		eventlog.Add("Der Browser ließ sich nicht öffnen: %v", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == a && (err != nil || again) {
		s.state.Address = a.byHand()
	}
	return s.state
}

// wait ends an attempt with the answer from the browser, or without one when
// the time is over or somebody ended it.
func (s *Service) wait(a *attempt) {
	defer a.close()
	select {
	case <-a.answered:
		s.end(a, a.err)
		a.linger()
	case <-a.ctx.Done():
		if errors.Is(a.ctx.Err(), context.DeadlineExceeded) {
			s.end(a, errors.New("Die Anmeldung wurde nicht abgeschlossen. Bitte versuch es noch einmal."))
		}
	}
}

// end notes how an attempt went, unless another one took its place.
func (s *Service) end(a *attempt, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current != a {
		return
	}
	s.current, s.state = nil, State{Phase: Done}
	if err != nil {
		eventlog.Add("Anmeldung bei ActaTempus: %v", err)
		s.state = State{Phase: Failed, Error: err.Error(), KeyOnly: errors.Is(err, acta.ErrNoSignIn)}
	}
}
