package actatest

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// questions is the part of the server that hands the questions of agents to
// the program and its answers back.
type questions struct {
	// Hold is how long a request stays open without a question, or 45 s.
	Hold time.Duration
	// Waits counts the requests for questions.
	Waits int
	// Busy sends them away for so many seconds.
	Busy int

	open   []*question
	turned chan struct{} // closed when something changed
}

type question struct {
	id, day, by string
	taken       bool
	answer      chan json.RawMessage
}

// Ask asks the program for a day, as an agent would, and returns its answer.
func (s *Server) Ask(ctx context.Context, day, by string) (json.RawMessage, error) {
	s.mu.Lock()
	s.next++
	q := &question{id: fmt.Sprintf("q%d", s.next), day: day, by: by, answer: make(chan json.RawMessage, 1)}
	s.open = append(s.open, q)
	s.turn()
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.open = slices.DeleteFunc(s.open, func(o *question) bool { return o == q })
	}()
	select {
	case a := <-q.answer:
		return a, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// turn wakes the requests that wait. It runs under the lock, as next does.
func (s *Server) turn() {
	if s.turned != nil {
		close(s.turned)
		s.turned = nil
	}
}

// computer answers what belongs to the questions; false is for everything
// else.
func (s *Server) computer(w http.ResponseWriter, r *http.Request) bool {
	path, ok := strings.CutPrefix(r.URL.Path, "/mcp/computer/")
	if !ok || r.Method != http.MethodPost {
		return false
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 200_000))
	if err != nil {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		return true
	}
	key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	switch path {
	case "wait":
		s.wait(w, r, key)
	case "answer":
		s.mu.Lock()
		defer s.mu.Unlock()
		if status := s.refuses(key); status != 0 {
			w.WriteHeader(status)
			return true
		}
		w.WriteHeader(s.take(body))
	default:
		http.NotFound(w, r)
	}
	return true
}

// refuses is the status of a refusal, or 0. It runs under the lock.
func (s *Server) refuses(key string) int {
	switch {
	case s.Down:
		return http.StatusServiceUnavailable
	case s.TooOld:
		return http.StatusNotFound
	case !s.knows(key):
		return http.StatusUnauthorized
	case s.Busy > 0:
		return http.StatusTooManyRequests
	}
	return 0
}

func (s *Server) wait(w http.ResponseWriter, r *http.Request, key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Waits++
	hold := s.Hold
	if hold == 0 {
		hold = 45 * time.Second
	}
	over := time.After(hold)
	for {
		if status := s.refuses(key); status != 0 {
			w.Header().Set("Retry-After", strconv.Itoa(s.Busy))
			w.WriteHeader(status)
			return
		}
		for _, q := range s.open {
			if !q.taken {
				q.taken = true
				answer(w, http.StatusOK, map[string]string{"id": q.id, "day": q.day, "by": q.by})
				return
			}
		}
		if s.turned == nil {
			s.turned = make(chan struct{})
		}
		turned := s.turned
		s.mu.Unlock()
		ended := false
		select {
		case <-turned:
		case <-over:
			w.WriteHeader(http.StatusNoContent)
			ended = true
		case <-r.Context().Done():
			ended = true
		}
		s.mu.Lock()
		if ended {
			return
		}
	}
}

func (s *Server) take(body []byte) int {
	var a struct{ ID string }
	if err := json.Unmarshal(body, &a); err != nil {
		return http.StatusBadRequest
	}
	for _, q := range s.open {
		if q.id == a.ID && q.taken && len(q.answer) == 0 {
			q.answer <- body
			return http.StatusNoContent
		}
	}
	return http.StatusNotFound
}
