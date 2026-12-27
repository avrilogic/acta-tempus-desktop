package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"screen-dvr/internal/acta/actatest"
	"screen-dvr/internal/config"
	"screen-dvr/internal/db"
	"screen-dvr/internal/state"
	"screen-dvr/internal/suggest"
	"screen-dvr/internal/tracker"
)

type memoryKey struct{ key string }

func (m *memoryKey) Get() (string, error) { return m.key, nil }
func (m *memoryKey) Set(k string) error   { m.key = k; return nil }
func (m *memoryKey) Delete() error        { m.key = ""; return nil }

type noHost struct{}

func (noHost) Autostart() (bool, error)          { return false, nil }
func (noHost) SetAutostart(bool) error           { return nil }
func (noHost) PickFolder(string) (string, error) { return "", nil }
func (noHost) OpenFolder(string) error           { return nil }
func (noHost) OpenURL(string) error              { return nil }
func (noHost) Front()                            {}

type fixture struct {
	t    *testing.T
	api  http.Handler
	keys *memoryKey
	acta *actatest.Server
	url  string
	file string
}

func setup(t *testing.T) *fixture {
	t.Helper()
	dir := t.TempDir()
	if err := db.Open(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	f := &fixture{t: t, keys: &memoryKey{}, acta: &actatest.Server{}, file: filepath.Join(dir, "config.yaml")}
	srv := httptest.NewServer(f.acta)
	t.Cleanup(srv.Close)
	f.url = srv.URL
	cfg := config.Default()
	cfg.OutputDir, cfg.ActaURL = dir, srv.URL
	cfg.RetentionDays, cfg.ActivityRetentionDays = 0, 0
	state.SetConfig(cfg)
	f.api = New("test", f.file, f.keys, noHost{}).Handler()
	return f
}

// call returns the status and decodes the answer into out.
func (f *fixture) call(method, path string, in, out any) int {
	f.t.Helper()
	body, _ := json.Marshal(in)
	r := httptest.NewRequest(method, path, bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	f.api.ServeHTTP(w, r)
	if out != nil {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			f.t.Fatalf("%s %s: %v in %s", method, path, err, w.Body)
		}
	}
	return w.Code
}

// work records an editor window yesterday from h:00 to h+1:00.
func work(t *testing.T, h int, folder string) (day string, start time.Time) {
	t.Helper()
	y := time.Now().AddDate(0, 0, -1)
	start = time.Date(y.Year(), y.Month(), y.Day(), h, 0, 0, 0, time.Local)
	id, err := db.Activity{}.Begin(start, tracker.Sample{Process: "Code.exe", Title: "a.go - " + folder + " - Visual Studio Code"})
	if err != nil {
		t.Fatal(err)
	}
	if err := (db.Activity{}).Extend(id, start.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	return start.Format(db.DayLayout), start
}

func TestBookingFromBlockToUndo(t *testing.T) {
	f := setup(t)
	f.keys.key = actatest.Key
	day, start := work(t, 9, "screen-dvr")
	work(t, 10, "edgegate")

	var v dayView
	if code := f.call("GET", "/api/day?day="+day, nil, &v); code != 200 || !v.Connected || len(v.Blocks) != 2 {
		t.Fatalf("%d %+v", code, v)
	}
	if b := v.Blocks[0]; b.Topic != "screen-dvr" || b.Pattern != "screen-dvr" || b.Start != start.UnixMilli() {
		t.Errorf("block %+v", b)
	}

	f.call("GET", "/api/acta/catalog", nil, nil)
	booking := map[string]any{"requestId": "r1", "start": v.Blocks[0].Start, "end": v.Blocks[0].End,
		"projectId": "p_dvr", "description": "Umbau"}
	// The booking goes through but its answer is lost: it waits, and the retry
	// must not book a second time.
	f.acta.Set(func(s *actatest.Server) { s.DropAnswers = 1 })
	var made struct{ ID string }
	if code := f.call("POST", "/api/acta/entries", booking, &made); code != 200 || made.ID != "" {
		t.Errorf("lost answer: %d %+v", code, made)
	}
	f.call("GET", "/api/day?day="+day, nil, &v)
	if len(v.Blocks) != 1 || len(v.Entries) != 1 || v.Entries[0].Waiting == 0 || v.Entries[0].Project == "" {
		t.Errorf("while it waits: %+v", v)
	}
	if code := f.call("POST", "/api/acta/entries", booking, &made); code != 200 || made.ID == "" {
		t.Fatalf("retry: %d %+v", code, made)
	}
	if f.acta.Writes != 1 {
		t.Errorf("%d entries written, want 1", f.acta.Writes)
	}

	f.call("GET", "/api/day?day="+day, nil, &v)
	if len(v.Blocks) != 1 || v.Blocks[0].Topic != "edgegate" || len(v.Entries) != 1 || !v.Entries[0].Mine {
		t.Errorf("after booking: %+v", v)
	}

	// Without a connection the day still knows what was booked from here.
	f.keys.key = "wrong"
	f.call("GET", "/api/day?day="+day, nil, &v)
	if v.ActaError == "" || len(v.Blocks) != 1 || len(v.Entries) != 1 {
		t.Errorf("offline: %+v", v)
	}
	f.keys.key = actatest.Key

	if code := f.call("DELETE", "/api/acta/entries/"+made.ID, nil, nil); code != 200 {
		t.Errorf("undo: %d", code)
	}
	f.call("GET", "/api/day?day="+day, nil, &v)
	if len(v.Blocks) != 2 || len(v.Entries) != 0 {
		t.Errorf("after undo: %+v", v)
	}
}

func TestRefusalsAndForeignEntries(t *testing.T) {
	f := setup(t)
	f.keys.key = actatest.Key
	day, start := work(t, 9, "x")
	f.acta.Add("p_web", "Besprechung", start.Add(30*time.Minute), start.Add(time.Hour))

	var v dayView
	f.call("GET", "/api/day?day="+day, nil, &v)
	if len(v.Blocks) != 1 || v.Blocks[0].End != start.Add(30*time.Minute).UnixMilli() || v.Entries[0].Mine {
		t.Fatalf("%+v", v)
	}
	var refused struct{ Error string }
	code := f.call("POST", "/api/acta/entries", map[string]any{"requestId": "r", "projectId": "p_dvr",
		"start": start.UnixMilli(), "end": start.Add(time.Hour).UnixMilli()}, &refused)
	if code != 409 || !strings.Contains(refused.Error, "Besprechung") {
		t.Errorf("%d %+v", code, refused)
	}
	if code := f.call("DELETE", "/api/acta/entries/"+v.Entries[0].ID, nil, nil); code != 400 {
		t.Errorf("undo of a foreign entry: %d", code)
	}
}

func TestRuleGivesProject(t *testing.T) {
	f := setup(t)
	day, _ := work(t, 9, "screen-dvr")
	rule := map[string]any{"field": "title", "pattern": "screen-dvr", "projectId": "p_dvr", "project": "ActaTempus Desktop"}
	if code := f.call("POST", "/api/rules", rule, nil); code != 200 {
		t.Fatal(code)
	}
	var v dayView
	f.call("GET", "/api/day?day="+day, nil, &v)
	if v.Blocks[0].ProjectID != "p_dvr" || v.Blocks[0].RuleID == 0 {
		t.Errorf("%+v", v.Blocks[0])
	}
	var st struct{ Topics []sum }
	f.call("GET", "/api/stats?from="+day+"&to="+day, nil, &st)
	if len(st.Topics) != 1 || st.Topics[0] != (sum{"ActaTempus Desktop", 3600}) {
		t.Errorf("%+v", st)
	}
	if v.Blocks[0].RuleText != "Fenstertitel enthält „screen-dvr“" || v.Blocks[0].Suggestion != nil {
		t.Errorf("%+v", v.Blocks[0])
	}

	// Changed to private: no project, and the statistics say no more than that.
	path := fmt.Sprintf("/api/rules/%d", v.Blocks[0].RuleID)
	rule["private"] = true
	if code := f.call("PUT", path, rule, nil); code != 200 {
		t.Fatal(code)
	}
	v = dayView{}
	f.call("GET", "/api/day?day="+day, nil, &v)
	if b := v.Blocks[0]; !b.Private || b.ProjectID != "" || b.Topic != "Privat" {
		t.Errorf("%+v", b)
	}
	f.call("GET", "/api/stats?from="+day+"&to="+day, nil, &st)
	if len(st.Topics) != 1 || st.Topics[0] != (sum{"Privat", 3600}) {
		t.Errorf("%+v", st)
	}

	rule["pattern"] = " x "
	if code := f.call("POST", "/api/rules", rule, nil); code != 400 {
		t.Errorf("one letter: %d", code)
	}
	if code := f.call("PUT", path, map[string]any{"field": "title", "pattern": "dvr"}, nil); code != 400 {
		t.Errorf("without a project: %d", code)
	}
}

func TestEarlierBookingsSuggestAProject(t *testing.T) {
	f := setup(t)
	f.keys.key = actatest.Key
	day, start := work(t, 9, "screen-dvr")
	for back := 1; back <= 3; back++ {
		at := start.AddDate(0, 0, -back)
		id, err := db.Activity{}.Begin(at, tracker.Sample{Process: "Code.exe", Title: "b.go - screen-dvr - Visual Studio Code"})
		if err == nil {
			err = db.Activity{}.Extend(id, at.Add(time.Hour))
		}
		if err != nil {
			t.Fatal(err)
		}
		f.acta.Add("p_dvr", "Umbau", at, at.Add(time.Hour))
	}
	f.call("GET", "/api/acta/catalog", nil, nil)
	var v dayView
	f.call("GET", "/api/day?day="+day, nil, &v)
	s := v.Blocks[0].Suggestion
	if s == nil || s.Sure != suggest.High || s.ProjectID != "p_dvr" || s.Project != "ActaTempus Desktop" || len(s.Reasons) != 1 {
		t.Fatalf("%+v", s)
	}
	if v.Blocks[0].ProjectID != "" {
		t.Error("a guess is not a rule")
	}
	f.call("DELETE", "/api/acta", nil, nil)
	v = dayView{}
	if f.call("GET", "/api/day?day="+day, nil, &v); v.Blocks[0].Suggestion != nil {
		t.Error("still there without a connection")
	}
}

func TestConnect(t *testing.T) {
	f := setup(t)
	var v actaView
	if f.call("GET", "/api/acta", nil, &v); v.HasKey || v.Error != "" {
		t.Errorf("without a key: %+v", v)
	}
	if code := f.call("PUT", "/api/acta", map[string]string{"url": f.url, "key": "wrong"}, nil); code != 400 || f.keys.key != "" {
		t.Errorf("wrong key: %d, stored %q", code, f.keys.key)
	}
	if code := f.call("PUT", "/api/acta", map[string]string{"url": f.url, "key": actatest.Key}, &v); code != 200 || !v.CanBook || v.Who.Person.Name == "" {
		t.Errorf("%d %+v", code, v)
	}
	if saved, err := config.Load(f.file); err != nil || saved.ActaURL != f.url {
		t.Errorf("config %+v, %v", saved, err)
	}
	// The stored key does not go to another address, nor does it come back.
	if code := f.call("PUT", "/api/acta", map[string]string{"url": "https://other.example"}, nil); code != 400 {
		t.Errorf("other address: %d", code)
	}
	r := httptest.NewRecorder()
	f.api.ServeHTTP(r, httptest.NewRequest("GET", "/api/acta", nil))
	if strings.Contains(r.Body.String(), actatest.Key) {
		t.Error("the key is in the answer")
	}
}

func TestConfig(t *testing.T) {
	f := setup(t)
	var out struct {
		Config  config.Config
		Restart bool
	}
	if code := f.call("PUT", "/api/config", map[string]any{"intervalSeconds": 5, "actaUrl": "https://evil.example"}, &out); code != 200 ||
		out.Config.IntervalSeconds != 5 || out.Config.JpegQuality != 50 || out.Config.ActaURL != f.url || out.Restart {
		t.Errorf("%d %+v", code, out)
	}
	if code := f.call("PUT", "/api/config", map[string]any{"jpegQuality": 0}, nil); code != 400 || state.Config().JpegQuality != 50 {
		t.Errorf("%d, quality %d", code, state.Config().JpegQuality)
	}
}

func TestCleanupKeepsTimesUnlessAsked(t *testing.T) {
	f := setup(t)
	day, start := work(t, 9, "x")
	s, _ := db.NewSession("s")
	for _, at := range []time.Time{start, start.AddDate(0, 0, -3)} {
		if err := db.Insert(s, at, "t", "p", 1, 1, 1, []byte("x")); err != nil {
			t.Fatal(err)
		}
	}
	var n struct{ Count, Deleted int }
	if f.call("GET", "/api/cleanup?from="+day+"&to="+day, nil, &n); n.Count != 1 {
		t.Errorf("preview %+v", n)
	}
	if f.call("POST", "/api/cleanup", map[string]any{"from": day, "to": day}, &n); n.Deleted != 1 {
		t.Errorf("deleted %+v", n)
	}
	var v dayView
	if f.call("GET", "/api/day?day="+day, nil, &v); v.ActiveSeconds != 3600 {
		t.Errorf("times gone: %+v", v)
	}
	f.call("POST", "/api/cleanup", map[string]any{"from": day, "to": day, "times": true}, &n)
	if f.call("GET", "/api/day?day="+day, nil, &v); v.ActiveSeconds != 0 {
		t.Errorf("times stayed: %+v", v)
	}
	if code := f.call("POST", "/api/cleanup", map[string]any{"from": "2026-12-02", "to": "2026-12-01"}, nil); code != 400 {
		t.Errorf("reversed span: %d", code)
	}
}

func TestFormsOfOtherPagesAreRefused(t *testing.T) {
	f := setup(t)
	r := httptest.NewRequest("POST", "/api/pause", strings.NewReader(`{"paused":true}`))
	r.Header.Set("Content-Type", "text/plain")
	w := httptest.NewRecorder()
	f.api.ServeHTTP(w, r)
	if w.Code != http.StatusUnsupportedMediaType || state.IsPaused() {
		t.Errorf("%d, paused %v", w.Code, state.IsPaused())
	}
}
