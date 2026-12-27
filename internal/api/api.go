// Package api is what the web UI talks to: JSON under /api/. Wails hands the
// requests of its own window to it inside the process; no port is open.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"screen-dvr/internal/acta"
	"screen-dvr/internal/clock"
	"screen-dvr/internal/config"
	"screen-dvr/internal/db"
	"screen-dvr/internal/eventlog"
	"screen-dvr/internal/export"
	"screen-dvr/internal/share"
	"screen-dvr/internal/signin"
	"screen-dvr/internal/state"
	"screen-dvr/internal/suggest"
)

// KeyStore keeps the ActaTempus API key.
type KeyStore interface {
	Get() (string, error)
	Set(key string) error
	Delete() error
}

// Host is what only the desktop program can do.
type Host interface {
	Autostart() (bool, error)
	SetAutostart(on bool) error
	// PickFolder asks for a folder; "" when the person cancels.
	PickFolder(start string) (string, error)
	// OpenFolder shows a folder in the file manager.
	OpenFolder(path string) error
	// OpenURL shows a web page in the browser of the person.
	OpenURL(url string) error
	// Front brings the window of the program in front of the others.
	Front()
}

// Server answers the web UI.
type Server struct {
	// Clock steers the person's time in ActaTempus. The program has to Run it.
	Clock *clock.Service

	version    string
	configFile string
	keys       KeyStore
	host       Host
	signin     *signin.Service

	// Share answers the agents that may ask for a day. The program has to Run
	// it too.
	Share *share.Service

	// connecting: one login at a time.
	connecting sync.Mutex
	// settings guards changes of the settings and the key: nobody may see the
	// key of one server with the address of another.
	settings sync.Mutex

	mu        sync.Mutex
	catalog   *acta.Catalog
	catalogAt time.Time
	stats     storage
	statsAt   time.Time
	model     *suggest.Model
	modelAt   time.Time
}

type storage struct {
	Count int64 `json:"count"`
	Bytes int64 `json:"bytes"`
}

// New returns the server.
func New(version, configFile string, keys KeyStore, host Host) *Server {
	s := &Server{version: version, configFile: configFile, keys: keys, host: host}
	s.Clock = clock.New(s.client)
	s.Clock.Booked = s.attachKept
	s.Share = share.New(s.sharing)
	s.signin = signin.New(version, host.OpenURL, s.acceptSignIn)
	return s
}

// Handler returns the routes under /api/.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	handle := func(pattern string, fn func(*http.Request) (any, error)) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			// A form of a foreign page cannot send JSON without asking first.
			if r.Method != http.MethodGet && r.Header.Get("Content-Type") != "application/json" {
				reply(w, http.StatusUnsupportedMediaType, map[string]string{"error": "JSON erwartet"})
				return
			}
			out, err := fn(r)
			if err != nil {
				replyError(w, err)
				return
			}
			if out == nil {
				out = struct{}{}
			}
			reply(w, http.StatusOK, out)
		})
	}

	handle("GET /api/status", s.getStatus)
	handle("POST /api/pause", s.postPause)
	handle("GET /api/days", s.getDays)
	handle("GET /api/shots", s.getShots)
	mux.HandleFunc("GET /api/shots/{id}/image", s.getImage)
	handle("GET /api/programs", s.getPrograms)
	mux.HandleFunc("GET /api/programs/icon", s.getIcon)
	handle("GET /api/pins", s.getPins)
	handle("POST /api/pins", s.postPin)
	handle("DELETE /api/pins/{id}", s.deletePin)
	mux.HandleFunc("GET /api/pins/{id}/image", s.getPinImage)
	handle("POST /api/pins/{id}/upload", s.uploadPin)
	handle("GET /api/day", s.getDay)
	handle("GET /api/stats", s.getStats)
	handle("GET /api/config", func(*http.Request) (any, error) { return state.Config(), nil })
	handle("PUT /api/config", s.putConfig)
	handle("GET /api/autostart", s.getAutostart)
	handle("PUT /api/autostart", s.putAutostart)
	handle("POST /api/folder/pick", s.pickFolder)
	handle("POST /api/folder/open", s.openFolder)
	handle("GET /api/cleanup", s.getCleanup)
	handle("POST /api/cleanup", s.postCleanup)
	handle("POST /api/vacuum", s.postVacuum)
	handle("POST /api/export", func(*http.Request) (any, error) {
		export.ZIPAll(state.Config().OutputDir)
		return nil, nil
	})
	handle("GET /api/logs", s.getLogs)
	handle("DELETE /api/logs", func(*http.Request) (any, error) { eventlog.Clear(); return nil, nil })
	handle("GET /api/rules", func(*http.Request) (any, error) { return db.Rules() })
	handle("POST /api/rules", s.postRule)
	handle("PUT /api/rules/{id}", s.putRule)
	handle("DELETE /api/rules/{id}", s.deleteRule)
	handle("GET /api/clock", func(*http.Request) (any, error) { return s.Clock.State() })
	handle("POST /api/clock/start", s.startTimer)
	handle("POST /api/clock/stop", s.stopTimer)
	handle("POST /api/clock/text", s.describeTimer)
	handle("POST /api/clock/in", s.clocked(func() error { return s.Clock.ClockIn() }))
	handle("POST /api/clock/out", s.clocked(func() error { return s.Clock.ClockOut() }))
	handle("POST /api/clock/sync", s.clocked(func() error { s.Clock.SyncWithin(actaTimeout); return nil }))
	handle("PUT /api/waiting/{id}", s.correctWaiting)
	handle("POST /api/waiting/{id}/retry", s.retryWaiting)
	handle("DELETE /api/waiting/{id}", s.discardWaiting)
	handle("GET /api/calendar", s.getCalendar)
	handle("GET /api/acta", s.getActa)
	handle("POST /api/acta/open", s.openActa)
	handle("PUT /api/acta", s.putActa)
	handle("DELETE /api/acta", s.deleteActa)
	handle("GET /api/acta/signin", func(*http.Request) (any, error) { return s.signin.State(), nil })
	handle("POST /api/acta/signin", s.startSignIn)
	handle("POST /api/acta/signin/open", func(*http.Request) (any, error) { return s.signin.Reopen(), nil })
	handle("DELETE /api/acta/signin", func(*http.Request) (any, error) { return s.signin.Cancel(), nil })
	handle("GET /api/acta/share", s.getShare)
	handle("PUT /api/acta/share", s.putShare)
	handle("GET /api/acta/catalog", s.getCatalog)
	handle("POST /api/acta/entries", s.postEntry)
	handle("DELETE /api/acta/entries/{id}", s.deleteEntry)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, http.StatusNotFound, map[string]string{"error": "Diesen Aufruf gibt es nicht."})
	})
	return mux
}

// invalid is an error the person can fix.
type invalid string

func (e invalid) Error() string { return string(e) }

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func replyError(w http.ResponseWriter, err error) {
	var bad invalid
	var wrong clock.Invalid
	var refused *acta.Refusal
	switch {
	case errors.As(err, &bad), errors.As(err, &wrong):
		reply(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	case errors.As(err, &refused):
		reply(w, http.StatusConflict, map[string]string{"error": refused.Message, "reason": refused.Reason})
	default:
		reply(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
	}
}

func decode(r *http.Request, into any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	if err := dec.Decode(into); err != nil {
		return invalid("Die Anfrage ist unvollständig.")
	}
	return nil
}

func (s *Server) getStatus(*http.Request) (any, error) {
	st, err := s.storage(false)
	if err != nil {
		return nil, err
	}
	return struct {
		Version  string       `json:"version"`
		Recorder state.Status `json:"recorder"`
		Storage  storage      `json:"storage"`
	}{s.version, state.Now(), st}, nil
}

// storage counts the screenshots at most every half minute; the UI asks every
// few seconds.
func (s *Server) storage(fresh bool) (storage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if fresh || time.Since(s.statsAt) > 30*time.Second {
		n, size, err := db.Stats()
		if err != nil {
			return storage{}, err
		}
		s.stats, s.statsAt = storage{n, size}, time.Now()
	}
	return s.stats, nil
}

func (s *Server) postPause(r *http.Request) (any, error) {
	var in struct {
		Paused bool `json:"paused"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	state.SetPaused(in.Paused)
	return state.Now(), nil
}

func (s *Server) getDays(r *http.Request) (any, error) {
	return db.Days(strings.TrimSpace(r.URL.Query().Get("q")))
}

func dayOf(r *http.Request) (day string, from, to time.Time, err error) {
	day = r.URL.Query().Get("day")
	from, to, err = db.DayRange(day)
	if err != nil {
		err = invalid("Diesen Tag gibt es nicht.")
	}
	return
}

func (s *Server) getShots(r *http.Request) (any, error) {
	_, from, to, err := dayOf(r)
	if err != nil {
		return nil, err
	}
	return db.ShotsBetween(from, to, strings.TrimSpace(r.URL.Query().Get("q")))
}

func (s *Server) getImage(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	data, err := db.LoadJPEG(id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	// Never into the browser cache on disk: a deleted screenshot is gone.
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}

func (s *Server) putConfig(r *http.Request) (any, error) {
	s.settings.Lock()
	defer s.settings.Unlock()
	old := state.Config()
	cfg := old
	if err := decode(r, &cfg); err != nil {
		return nil, err
	}
	cfg.OutputDir = strings.TrimSpace(cfg.OutputDir)
	cfg.ActaURL = old.ActaURL // only together with a key, see putActa
	if cfg.Monitors == nil {
		cfg.Monitors = []int{}
	}
	if err := cfg.Validate(); err != nil {
		return nil, invalid(err.Error())
	}
	if err := s.save(cfg); err != nil {
		return nil, err
	}
	state.Restart(cfg)
	go Cleanup(cfg)
	return struct {
		Config  config.Config `json:"config"`
		Restart bool          `json:"restart"` // the new folder counts after a restart
	}{cfg, cfg.OutputDir != old.OutputDir}, nil
}

// change edits what belongs to the connection. That counts at once, also when
// the file cannot be written.
func (s *Server) change(edit func(*config.Config) error) error {
	s.settings.Lock()
	defer s.settings.Unlock()
	cfg := state.Config()
	if err := edit(&cfg); err != nil {
		return err
	}
	state.SetConfig(cfg)
	return s.save(cfg)
}

// save runs under the lock of the settings.
func (s *Server) save(cfg config.Config) error {
	if err := config.Save(s.configFile, cfg); err != nil {
		return fmt.Errorf("Die Einstellungen ließen sich nicht speichern: %w", err)
	}
	state.SetConfig(cfg)
	return nil
}

// Cleanup deletes what is older than the retention of cfg.
func Cleanup(cfg config.Config) {
	if cfg.RetentionDays > 0 {
		if _, err := db.Cleanup(cfg.RetentionDays); err != nil {
			eventlog.Add("Aufräumen: %v", err)
		}
	}
	if cfg.ActivityRetentionDays > 0 {
		if _, err := db.CleanupActivity(cfg.ActivityRetentionDays); err != nil {
			eventlog.Add("Aufräumen der Zeiten: %v", err)
		}
	}
}

func (s *Server) getAutostart(*http.Request) (any, error) {
	on, err := s.host.Autostart()
	return map[string]bool{"enabled": on}, err
}

func (s *Server) putAutostart(r *http.Request) (any, error) {
	var in struct {
		Enabled bool `json:"enabled"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if err := s.host.SetAutostart(in.Enabled); err != nil {
		return nil, err
	}
	return in, nil
}

func (s *Server) pickFolder(r *http.Request) (any, error) {
	start, err := filepath.Abs(state.Config().OutputDir)
	if err != nil {
		return nil, err
	}
	folder, err := s.host.PickFolder(start)
	return map[string]string{"folder": folder}, err
}

func (s *Server) openFolder(*http.Request) (any, error) {
	dir, err := filepath.Abs(state.Config().OutputDir)
	if err != nil {
		return nil, err
	}
	return nil, s.host.OpenFolder(dir)
}

// span reads from and to, two days that both count. An empty from means since
// ever, an empty to until now.
func span(r *http.Request) (from, to time.Time, err error) {
	return parseSpan(r.URL.Query().Get("from"), r.URL.Query().Get("to"))
}

func parseSpan(a, b string) (from, to time.Time, err error) {
	from, to = time.UnixMilli(0), time.Now()
	if a != "" {
		if from, _, err = db.DayRange(a); err != nil {
			return from, to, invalid("„Von“ ist kein Tag.")
		}
	}
	if b != "" {
		if _, to, err = db.DayRange(b); err != nil {
			return from, to, invalid("„Bis“ ist kein Tag.")
		}
	}
	if !from.Before(to) {
		return from, to, invalid("„Von“ liegt nach „Bis“.")
	}
	return from, to, nil
}

func (s *Server) getCleanup(r *http.Request) (any, error) {
	from, to, err := span(r)
	if err != nil {
		return nil, err
	}
	n, size, err := db.CountRange(from.UnixMilli(), to.UnixMilli()-1)
	return storage{n, size}, err
}

func (s *Server) postCleanup(r *http.Request) (any, error) {
	var in struct {
		From  string `json:"from"`
		To    string `json:"to"`
		Times bool   `json:"times"` // the recorded times as well
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	from, to, err := parseSpan(in.From, in.To)
	if err != nil {
		return nil, err
	}
	deleted, err := db.DeleteRange(from.UnixMilli(), to.UnixMilli()-1)
	if err != nil {
		return nil, err
	}
	if in.Times {
		if _, err := db.DeleteActivityRange(from.UnixMilli(), to.UnixMilli()-1); err != nil {
			return nil, err
		}
	}
	_, err = s.storage(true)
	return map[string]int64{"deleted": deleted}, err
}

func (s *Server) postVacuum(*http.Request) (any, error) {
	if err := db.Vacuum(); err != nil {
		return nil, err
	}
	return s.storage(true)
}

func (s *Server) getLogs(*http.Request) (any, error) {
	type line struct {
		At  int64  `json:"at"`
		Msg string `json:"msg"`
	}
	out := []line{}
	for _, e := range eventlog.Entries() {
		out = append(out, line{e.Time.UnixMilli(), e.Msg})
	}
	return out, nil
}

// actaTimeout bounds a call that a page waits for.
const actaTimeout = 10 * time.Second

func withTimeout(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), actaTimeout)
}
