package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"screen-dvr/internal/acta"
	"screen-dvr/internal/blocks"
	"screen-dvr/internal/clock"
	"screen-dvr/internal/db"
	"screen-dvr/internal/eventlog"
	"screen-dvr/internal/state"
)

func (s *Server) client() (*acta.Client, error) {
	s.settings.Lock()
	defer s.settings.Unlock()
	return s.connection()
}

// connection runs under the lock of the settings.
func (s *Server) connection() (*acta.Client, error) {
	key, err := s.keys.Get()
	if err != nil {
		return nil, err
	}
	return acta.New(state.Config().ActaURL, key, s.version)
}

type actaView struct {
	URL    string `json:"url"`
	HasKey bool   `json:"hasKey"`
	// SignedIn: the key came from signing in, nobody ever saw it.
	SignedIn bool      `json:"signedIn"`
	Who      *acta.Who `json:"who"`
	CanBook  bool      `json:"canBook"`
	Error    string    `json:"error"`
	// Expired: the key does not work any more.
	Expired bool `json:"expired"`
}

// getActa shows the connection. The key itself never leaves the store.
func (s *Server) getActa(r *http.Request) (any, error) {
	cfg := state.Config()
	view := actaView{URL: cfg.ActaURL}
	client, err := s.client()
	if errors.Is(err, acta.ErrNoKey) {
		return view, nil
	}
	view.HasKey, view.SignedIn = true, cfg.ActaSignedIn
	if err == nil {
		ctx, cancel := withTimeout(r)
		defer cancel()
		var who acta.Who
		if who, err = client.WhoAmI(ctx); err == nil {
			view.Who, view.CanBook = &who, who.CanBook()
			return view, nil
		}
	}
	view.Error, view.Expired = err.Error(), errors.Is(err, acta.ErrKeyRefused)
	return view, nil
}

// putActa takes an address and a key that a person entered.
func (s *Server) putActa(r *http.Request) (any, error) {
	var in struct {
		URL string `json:"url"`
		Key string `json:"key"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	cfg := state.Config()
	in.URL, in.Key = strings.TrimSpace(in.URL), strings.TrimSpace(in.Key)
	stored, err := s.keys.Get()
	if err != nil {
		return nil, err
	}
	if in.Key == "" {
		// The stored key only ever goes to the address it was entered for.
		if in.URL != cfg.ActaURL {
			return nil, invalid("Für eine neue Adresse bitte auch den API-Schlüssel eingeben.")
		}
		in.Key = stored
	}
	l := login{url: in.URL, key: in.Key, signedIn: cfg.ActaSignedIn && in.Key == stored}
	who, err := s.connect(r.Context(), l)
	if err != nil {
		return nil, err
	}
	s.signin.Cancel()
	return actaView{URL: l.url, HasKey: true, SignedIn: l.signedIn, Who: &who, CanBook: who.CanBook()}, nil
}

func (s *Server) forgetCatalog() error {
	s.mu.Lock()
	s.catalog, s.model = nil, nil
	s.mu.Unlock()
	return db.Forget(cacheCatalog)
}

// openActa shows ActaTempus in the browser.
func (s *Server) openActa(*http.Request) (any, error) {
	client, err := s.client()
	if err != nil {
		return nil, invalid(err.Error())
	}
	return nil, s.host.OpenURL(strings.TrimSuffix(client.Endpoint(), "/mcp"))
}

// cacheCatalog keeps the projects for the time without a connection.
const cacheCatalog = "catalog"

func (s *Server) getCatalog(r *http.Request) (any, error) {
	s.mu.Lock()
	cached, at := s.catalog, s.catalogAt
	s.mu.Unlock()
	if cached != nil && time.Since(at) < 5*time.Minute && r.URL.Query().Get("fresh") == "" {
		return cached, nil
	}
	empty := acta.Catalog{Projects: []acta.Project{}, Activities: []acta.Activity{}}
	client, err := s.client()
	if errors.Is(err, acta.ErrNoKey) {
		return empty, nil
	}
	if err != nil {
		return nil, err
	}
	ctx, cancel := withTimeout(r)
	defer cancel()
	cat, err := client.Catalog(ctx)
	if err != nil {
		// The one of the last time does.
		if ok, dbErr := db.Recall(cacheCatalog, &empty); ok && dbErr == nil {
			return empty, nil
		}
		return nil, err
	}
	s.mu.Lock()
	s.catalog, s.catalogAt = &cat, time.Now()
	s.mu.Unlock()
	return cat, db.Remember(cacheCatalog, cat)
}

// knownCatalog is the catalog of the last time, without asking ActaTempus. It
// is empty when nobody ever fetched it.
func (s *Server) knownCatalog() (cat acta.Catalog) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.catalog != nil {
		return *s.catalog
	}
	_, _ = db.Recall(cacheCatalog, &cat)
	return cat
}

// named adds the names to a task, for showing it before ActaTempus answers.
func (s *Server) named(t clock.Task) clock.Task {
	cat := s.knownCatalog()
	t.Project, t.Activity = "", ""
	for _, p := range cat.Projects {
		if p.ID == t.ProjectID {
			t.Project = p.Title
		}
	}
	for _, a := range cat.Activities {
		if a.ID == t.ActivityID {
			t.Activity = a.Name
		}
	}
	t.Description = strings.TrimSpace(t.Description)
	return t
}

// postEntry books a stretch of time. Without a connection the booking waits,
// and the answer has no id.
func (s *Server) postEntry(r *http.Request) (any, error) {
	var in struct {
		clock.Task
		RequestID string `json:"requestId"`
		Start     int64  `json:"start"`
		End       int64  `json:"end"`
		Pictures  bool   `json:"pictures"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if in.RequestID == "" {
		return nil, invalid("Die Buchung hat keine Kennung.")
	}
	id, err := s.Clock.Book(in.RequestID, s.named(in.Task), time.UnixMilli(in.Start), time.UnixMilli(in.End), in.Pictures)
	s.unlearn()
	return map[string]string{"id": id}, err
}

// deleteEntry takes back a booking made here, and only that.
func (s *Server) deleteEntry(r *http.Request) (any, error) {
	id := r.PathValue("id")
	op, err := db.BookingOperation(id)
	if err != nil {
		return nil, err
	}
	if op == "" {
		return nil, invalid("Dieser Eintrag wurde nicht von hier gebucht. Bitte in ActaTempus ändern.")
	}
	client, err := s.client()
	if err != nil {
		return nil, invalid(err.Error())
	}
	ctx, cancel := withTimeout(r)
	defer cancel()
	if err := client.Revert(ctx, "undo-"+op, op); err != nil {
		return nil, err
	}
	eventlog.Add("Buchung zurückgenommen")
	s.Clock.Works()
	s.unlearn()
	if err := db.FreePins(id); err != nil {
		return nil, err
	}
	return nil, db.DeleteBooking(id)
}

// readRule takes a rule as a person entered it.
func readRule(r *http.Request) (rule blocks.Rule, err error) {
	if err := decode(r, &rule); err != nil {
		return rule, err
	}
	rule.Pattern, rule.Unless = strings.TrimSpace(rule.Pattern), strings.TrimSpace(rule.Unless)
	rule.Description = strings.TrimSpace(rule.Description)
	if rule.Private {
		rule.ProjectID, rule.Project, rule.ActivityID, rule.Description = "", "", "", ""
	}
	switch {
	case rule.Field != "title" && rule.Field != "process":
		return rule, invalid("Eine Regel sucht im Fenstertitel oder im Programm.")
	case len([]rune(rule.Pattern)) < 2 || len([]rune(rule.Unless)) == 1:
		return rule, invalid("Ein Suchtext braucht mindestens zwei Zeichen.")
	case rule.ProjectID == "" && !rule.Private:
		return rule, invalid("Bitte ein Projekt wählen.")
	}
	return rule, nil
}

func (s *Server) postRule(r *http.Request) (any, error) {
	rule, err := readRule(r)
	if err != nil {
		return nil, err
	}
	if err := db.SaveRule(rule); err != nil {
		return nil, err
	}
	return db.Rules()
}

func (s *Server) putRule(r *http.Request) (any, error) {
	rule, err := readRule(r)
	if err != nil {
		return nil, err
	}
	if rule.ID, err = strconv.ParseInt(r.PathValue("id"), 10, 64); err != nil {
		return nil, invalid("Diese Regel gibt es nicht.")
	}
	if err := db.ChangeRule(rule); errors.Is(err, db.ErrRuleTaken) {
		return nil, invalid(err.Error())
	} else if err != nil {
		return nil, err
	}
	return db.Rules()
}

func (s *Server) deleteRule(r *http.Request) (any, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return nil, invalid("Diese Regel gibt es nicht.")
	}
	if err := db.DeleteRule(id); err != nil {
		return nil, err
	}
	return db.Rules()
}
