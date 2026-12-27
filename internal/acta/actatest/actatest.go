// Package actatest is a small stand-in for ActaTempus' MCP service, for signing
// in to it and for its agents that ask for a day, for tests and for working on the web UI without a server.
// It keeps entries, timer and Stempeluhr in memory and refuses overlaps, as the
// real one does.
package actatest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// Key is a key it takes. The others come from signing in.
const Key = "atk_test"

// Server is the stand-in; it is an http.Handler.
type Server struct {
	mu      sync.Mutex
	entries []entry
	answers map[string]any
	next    int
	// Writes counts the entries created, to find double bookings.
	Writes int
	// DropAnswers makes the next n writes go through without an answer.
	DropAnswers int
	// Down refuses every call, as without a server.
	Down bool
	// Files counts the pictures of each entry.
	Files map[string]int
	// Clock: working time comes from the Stempeluhr.
	Clock bool

	// Person is who the key belongs to, or Kai Beispiel.
	Person string

	signIns
	questions
	timer    *timer
	sessions []session
}

type timer struct {
	version                        int
	project, activity, description string
	since                          time.Time
}

type session struct{ start, end time.Time }

// Timer returns the project and the text of the running timer.
func (s *Server) Timer() (project, description string, since time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.timer == nil {
		return "", "", time.Time{}
	}
	return s.timer.project, s.timer.description, s.timer.since
}

// SetTimer starts or, without a project, removes the timer, as in the browser.
func (s *Server) SetTimer(project string, since time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.timer = nil
	if project != "" {
		s.next++
		s.timer = &timer{version: s.next, project: project, since: since}
	}
}

// Set changes the switches while calls may be under way.
func (s *Server) Set(change func(*Server)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	change(s)
	s.turn()
}

// Booked lists the entries as "project start–end text".
func (s *Server) Booked() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []string{}
	for _, e := range s.entries {
		out = append(out, strings.TrimSpace(fmt.Sprintf("%s %s–%s %s", e.project,
			e.start.Local().Format("15:04"), e.end.Local().Format("15:04"), e.description)))
	}
	return out
}

type entry struct {
	id, op, project, activity, description string
	start, end                             time.Time
}

var activities = []map[string]any{{"id": "a_dev", "name": "Entwicklung"}, {"id": "a_meet", "name": "Besprechung"}}

// named returns id and name of an activity, or two nulls.
func named(activity string) (id, name any) {
	for _, a := range activities {
		if a["id"] == activity {
			return a["id"], a["name"]
		}
	}
	return nil, nil
}

func titled(project string) (title string, customer any) {
	for _, p := range projects {
		if p["id"] == project {
			return p["title"].(string), p["customer"]
		}
	}
	return "", nil
}

var projects = []map[string]any{
	{"id": "p_acta", "title": "ActaTempus", "customer": nil, "status": "active"},
	{"id": "p_dvr", "title": "ActaTempus Desktop", "customer": nil, "status": "internal"},
	{"id": "p_web", "title": "Website", "customer": "Muster GmbH", "status": "active"},
}

// Add books an entry directly.
func (s *Server) Add(projectID, description string, start, end time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.add(projectID, "", description, start, end)
}

func (s *Server) add(projectID, activity, description string, start, end time.Time) entry {
	s.next++
	e := entry{fmt.Sprintf("e%d", s.next), fmt.Sprintf("op%d", s.next), projectID, activity, description, start, end}
	s.entries = append(s.entries, e)
	return e
}

func shape(e entry) map[string]any {
	title, customer := titled(e.project)
	activityID, activity := named(e.activity)
	return map[string]any{"id": e.id, "start": e.start.Format(time.RFC3339), "end": e.end.Format(time.RFC3339),
		"projectId": e.project, "project": title, "customer": customer,
		"activityId": activityID, "activity": activity, "description": e.description}
}

func (s *Server) shapeTimer() map[string]any {
	t := s.timer
	if t == nil {
		return map[string]any{"running": false}
	}
	title, _ := titled(t.project)
	activityID, activity := named(t.activity)
	return map[string]any{"running": true, "here": true, "version": t.version, "projectId": t.project, "project": title,
		"activityId": activityID, "activity": activity, "description": t.description,
		"since": t.since.Format(time.RFC3339), "state": "running", "elapsedSec": int(time.Since(t.since).Seconds())}
}

func (s *Server) shapeClock() any {
	if !s.Clock {
		return nil
	}
	out := []any{}
	for _, p := range s.sessions {
		var end any
		if !p.end.IsZero() {
			end = p.end.Format(time.RFC3339)
		}
		out = append(out, map[string]any{"start": p.start.Format(time.RFC3339), "end": end})
	}
	return map[string]any{"sessions": out, "unresolved": false}
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if s.signIn(w, r) || s.computer(w, r) {
		return
	}
	entryID, isFile := strings.CutSuffix(strings.TrimPrefix(r.URL.Path, "/mcp/entries/"), "/documents")
	if r.URL.Path != "/mcp" && !isFile {
		http.NotFound(w, r)
		return
	}
	if !s.takes(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if isFile {
		s.attach(w, r, entryID)
		return
	}
	var req struct {
		Params struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		} `json:"params"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Down {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	args := map[string]string{}
	for name, value := range req.Params.Arguments {
		args[name] = fmt.Sprint(value)
	}
	answer, done := s.answers[args["requestId"]]
	if !done {
		answer = s.run(req.Params.Name, args)
		if id := args["requestId"]; id != "" {
			if s.answers == nil {
				s.answers = map[string]any{}
			}
			s.answers[id] = answer
		}
	}
	if args["requestId"] != "" && s.DropAnswers > 0 {
		s.DropAnswers--
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": 1,
		"result": map[string]any{"content": []any{}, "structuredContent": answer}})
}

// attach takes a picture for an entry, as POST /mcp/entries/{id}/documents.
func (s *Server) attach(w http.ResponseWriter, r *http.Request, entryID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	file, _, err := r.FormFile("file")
	known := slices.ContainsFunc(s.entries, func(e entry) bool { return e.id == entryID })
	w.Header().Set("Content-Type", "application/json")
	if err != nil || !known {
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "not_found", "message": "Diesen Eintrag gibt es nicht."})
		return
	}
	defer file.Close()
	if s.Files == nil {
		s.Files = map[string]int{}
	}
	s.Files[entryID]++
	_ = json.NewEncoder(w).Encode(map[string]any{"success": true})
}

func (s *Server) run(tool string, args map[string]string) any {
	switch tool {
	case "whoami":
		person := s.Person
		if person == "" {
			person = "Kai Beispiel"
		}
		return map[string]any{
			"person":       map[string]any{"name": person, "initials": "KB"},
			"organisation": map[string]any{"name": "Beispiel"},
			"rights":       []string{"read", "describe", "book", "clock"},
			"writeWindow":  map[string]any{"days": 30, "unlimited": false},
			"key":          map[string]any{"name": "DVR", "expiresAt": "2027-06-30T00:00:00+02:00"},
		}
	case "list_projects":
		return map[string]any{"projects": projects, "activities": activities}
	case "get_day":
		mode := "entries"
		if s.Clock {
			mode = "clock"
		}
		return map[string]any{"entries": s.between(args["day"], args["day"]), "timer": s.shapeTimer(),
			"worked": map[string]any{"mode": mode}, "clock": s.shapeClock()}
	case "list_entries":
		return map[string]any{"entries": s.between(args["from"], args["to"]), "nextCursor": nil}
	case "start_timer":
		if s.timer != nil {
			return refusal("invalid", "Es läuft bereits eine Uhr.")
		}
		since, _ := time.Parse(time.RFC3339, args["start"])
		s.next++
		s.timer = &timer{s.next, args["projectId"], args["activityId"], args["description"], since.Local()}
		return map[string]any{"ok": true, "timer": s.shapeTimer()}
	case "stop_timer", "describe_timer":
		t := s.timer
		if t == nil {
			return refusal("not_found", "In dieser Organisation läuft keine Uhr.")
		}
		if fmt.Sprint(t.version) != args["version"] {
			return refusal("stale", "Die Uhr wurde inzwischen geändert.")
		}
		if tool == "describe_timer" {
			s.next++
			t.version, t.description = s.next, args["description"]
			return map[string]any{"ok": true, "timer": s.shapeTimer()}
		}
		end, _ := time.Parse(time.RFC3339, args["end"])
		if !end.After(t.since) {
			return refusal("invalid", "Die Endzeit liegt vor dem Start der Uhr.")
		}
		s.timer = nil
		s.Writes++
		return map[string]any{"ok": true, "entries": []any{shape(s.add(t.project, t.activity, t.description, t.since, end.Local()))}}
	case "clock_in", "clock_out":
		at, _ := time.Parse(time.RFC3339, args["at"])
		n := len(s.sessions)
		in := n > 0 && s.sessions[n-1].end.IsZero()
		if in == (tool == "clock_in") {
			return refusal("invalid", "Schon eingestempelt oder noch nicht.")
		}
		if in {
			s.sessions[n-1].end = at.Local()
		} else {
			s.sessions = append(s.sessions, session{start: at.Local()})
		}
		return map[string]any{"ok": true, "clock": s.shapeClock()}
	case "create_entry":
		start, _ := time.Parse(time.RFC3339, args["start"])
		end, _ := time.Parse(time.RFC3339, args["end"])
		for _, e := range s.entries {
			if start.Before(e.end) && end.After(e.start) {
				return refusal("overlap", "Der Eintrag überschneidet sich mit „"+e.description+"“.")
			}
		}
		s.Writes++
		e := s.add(args["projectId"], args["activityId"], args["description"], start.Local(), end.Local())
		return map[string]any{"ok": true, "entry": shape(e), "operationId": e.op}
	case "revert_change":
		for i, e := range s.entries {
			if e.op == args["operationId"] {
				s.entries = append(s.entries[:i], s.entries[i+1:]...)
				return map[string]any{"ok": true}
			}
		}
		return refusal("not_found", "Diese Änderung gibt es nicht.")
	}
	return refusal("invalid", "Unbekanntes Werkzeug "+tool)
}

func refusal(reason, message string) map[string]any {
	return map[string]any{"ok": false, "reason": reason, "message": message}
}

func (s *Server) between(from, to string) []any {
	out := []any{}
	for _, e := range s.entries {
		if day := e.start.Format("2006-01-02"); from <= day && day <= to {
			out = append(out, shape(e))
		}
	}
	return out
}
