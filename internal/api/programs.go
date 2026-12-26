package api

import (
	"net/http"
	"time"

	"screen-dvr/internal/blocks"
	"screen-dvr/internal/db"
)

type program struct {
	Process string `json:"process"`
	Name    string `json:"name"`
	Color   int    `json:"color"` // 1 to colorSlots; 0: one of the others
	Icon    bool   `json:"icon"`
}

const (
	// colorSlots is how many programs get a color of their own. More could no
	// longer be told apart.
	colorSlots = 8
	// colorDays is the time that decides which programs these are.
	colorDays = 30
)

// getPrograms lists the recorded programs, the most used first, with their
// colors.
func (s *Server) getPrograms(*http.Request) (any, error) {
	list, err := db.Programs(time.Now().AddDate(0, 0, -colorDays))
	if err != nil {
		return nil, err
	}
	// Two exes can be one program, such as the old and the new Outlook.
	times := map[string]time.Duration{}
	for _, p := range list {
		times[blocks.ProgramName(p.Process)] += p.Recent
	}
	var ranked []string
	for _, p := range sums(times) {
		if p.Seconds > 0 {
			ranked = append(ranked, p.Name)
		}
	}
	colors, err := s.colors(ranked)
	if err != nil {
		return nil, err
	}
	out := []program{}
	for _, p := range list {
		name := blocks.ProgramName(p.Process)
		out = append(out, program{p.Process, name, colors[name], p.HasIcon})
	}
	return out, nil
}

func (s *Server) colors(ranked []string) (map[string]int, error) {
	s.mu.Lock() // two pages asking at once must agree
	defer s.mu.Unlock()
	old, err := db.Colors()
	if err != nil {
		return nil, err
	}
	next := assignColors(old, ranked)
	same := len(old) == len(next)
	for name, slot := range next {
		same = same && old[name] == slot
	}
	if same {
		return old, nil
	}
	return next, db.SaveColors(next)
}

// assignColors gives the first programs a slot each. A color belongs to its
// program: it stays while the program is somewhere near the top, so a changed
// order does not repaint yesterday's pictures.
func assignColors(old map[string]int, ranked []string) map[string]int {
	next, taken := map[string]int{}, map[int]bool{}
	for i, name := range ranked {
		if slot := old[name]; slot > 0 && slot <= colorSlots && i < colorSlots*3/2 {
			next[name], taken[slot] = slot, true
		}
	}
	free := 1
	for _, name := range ranked[:min(len(ranked), colorSlots)] {
		if next[name] > 0 {
			continue
		}
		for taken[free] {
			free++
		}
		if free > colorSlots {
			break
		}
		next[name], taken[free] = free, true
	}
	return next
}

func (s *Server) getIcon(w http.ResponseWriter, r *http.Request) {
	png, err := db.Icon(r.URL.Query().Get("process"))
	if err != nil || png == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	_, _ = w.Write(png)
}
