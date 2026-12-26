// Package actatest is a small stand-in for ActaTempus' MCP service, for tests
// and for working on the web UI without a server. It keeps entries in memory
// and refuses overlaps, as the real one does.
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

// Key is the only key it takes.
const Key = "atk_test"

// Server is the stand-in; it is an http.Handler.
type Server struct {
	mu      sync.Mutex
	entries []entry
	answers map[string]any
	next    int
	// Writes counts the entries created, to find double bookings.
	Writes int
	// DropAnswers makes the next n bookings go through without an answer.
	DropAnswers int
	// Files counts the pictures of each entry.
	Files map[string]int
}

type entry struct {
	id, op, project, description string
	start, end                   time.Time
}

var projects = []map[string]any{
	{"id": "p_acta", "title": "ActaTempus", "customer": nil, "status": "active"},
	{"id": "p_dvr", "title": "ActaTempus DVR", "customer": nil, "status": "internal"},
	{"id": "p_web", "title": "Website", "customer": "Muster GmbH", "status": "active"},
}

// Add books an entry directly.
func (s *Server) Add(projectID, description string, start, end time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.add(projectID, description, start, end)
}

func (s *Server) add(projectID, description string, start, end time.Time) entry {
	s.next++
	e := entry{fmt.Sprintf("e%d", s.next), fmt.Sprintf("op%d", s.next), projectID, description, start, end}
	s.entries = append(s.entries, e)
	return e
}

func shape(e entry) map[string]any {
	title, customer := "", any(nil)
	for _, p := range projects {
		if p["id"] == e.project {
			title, customer = p["title"].(string), p["customer"]
		}
	}
	return map[string]any{"id": e.id, "start": e.start.Format(time.RFC3339), "end": e.end.Format(time.RFC3339),
		"projectId": e.project, "project": title, "customer": customer, "activity": nil, "description": e.description}
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	entryID, isFile := strings.CutSuffix(strings.TrimPrefix(r.URL.Path, "/mcp/entries/"), "/documents")
	if r.URL.Path != "/mcp" && !isFile {
		http.NotFound(w, r)
		return
	}
	if r.Header.Get("Authorization") != "Bearer "+Key {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if isFile {
		s.attach(w, r, entryID)
		return
	}
	var req struct {
		Params struct {
			Name      string            `json:"name"`
			Arguments map[string]string `json:"arguments"`
		} `json:"params"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	args := req.Params.Arguments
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
	if req.Params.Name == "create_entry" && s.DropAnswers > 0 {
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
		return map[string]any{
			"person":       map[string]any{"name": "Kai Beispiel", "initials": "KB"},
			"organisation": map[string]any{"name": "Beispiel"},
			"rights":       []string{"read", "describe", "book"},
			"key":          map[string]any{"name": "DVR", "expiresAt": "2027-06-30T00:00:00+02:00"},
		}
	case "list_projects":
		return map[string]any{"projects": projects, "activities": []any{
			map[string]any{"id": "a_dev", "name": "Entwicklung"}, map[string]any{"id": "a_meet", "name": "Besprechung"},
		}}
	case "get_day":
		out := []any{}
		for _, e := range s.entries {
			if e.start.Format("2006-01-02") == args["day"] {
				out = append(out, shape(e))
			}
		}
		return map[string]any{"entries": out, "timer": map[string]any{"running": false}, "writable": true}
	case "create_entry":
		start, _ := time.Parse(time.RFC3339, args["start"])
		end, _ := time.Parse(time.RFC3339, args["end"])
		for _, e := range s.entries {
			if start.Before(e.end) && end.After(e.start) {
				return map[string]any{"ok": false, "reason": "overlap", "message": "Der Eintrag überschneidet sich mit „" + e.description + "“."}
			}
		}
		s.Writes++
		e := s.add(args["projectId"], args["description"], start.Local(), end.Local())
		return map[string]any{"ok": true, "entry": shape(e), "operationId": e.op}
	case "revert_change":
		for i, e := range s.entries {
			if e.op == args["operationId"] {
				s.entries = append(s.entries[:i], s.entries[i+1:]...)
				return map[string]any{"ok": true}
			}
		}
		return map[string]any{"ok": false, "reason": "not_found", "message": "Diese Änderung gibt es nicht."}
	}
	return map[string]any{"ok": false, "reason": "invalid", "message": "Unbekanntes Werkzeug " + tool}
}
