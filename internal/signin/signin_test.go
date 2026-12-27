package signin

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"screen-dvr/internal/acta/actatest"
)

type fixture struct {
	*Service
	t       *testing.T
	acta    *actatest.Server
	url     string
	opened  chan string // the pages that the program opened
	granted []Grant
}

func setup(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{t: t, acta: &actatest.Server{}, opened: make(chan string, 8)}
	srv := httptest.NewServer(f.acta)
	t.Cleanup(srv.Close)
	f.url = srv.URL
	f.Service = New("test", func(url string) error { f.opened <- url; return nil },
		func(_ context.Context, g Grant) error { f.granted = append(f.granted, g); return nil })
	t.Cleanup(func() { f.Cancel() })
	return f
}

// start begins a sign-in and returns the page that opens and the address to
// which it answers.
func (f *fixture) start() (page, callback string) {
	f.t.Helper()
	if st := f.Start(f.url); st != (State{Phase: Waiting}) {
		f.t.Fatalf("after the start: %+v", st)
	}
	page = <-f.opened
	u, err := url.Parse(page)
	if err != nil {
		f.t.Fatal(err)
	}
	return page, u.Query().Get("redirect_uri")
}

// browse opens an address as a browser does and returns what it shows.
func (f *fixture) browse(address string) (res *http.Response, text string) {
	f.t.Helper()
	res, err := http.Get(address)
	if err != nil {
		f.t.Fatal(err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	return res, string(data)
}

// ends waits until the sign-in is over.
func (f *fixture) ends(want Phase) State {
	f.t.Helper()
	for range 200 {
		if st := f.State(); st.Phase != Waiting {
			if st.Phase != want {
				f.t.Fatalf("%+v, want %s", st, want)
			}
			return st
		}
		time.Sleep(10 * time.Millisecond)
	}
	f.t.Fatal("still waiting")
	return State{}
}

func TestSignIn(t *testing.T) {
	f := setup(t)
	page, callback := f.start()
	if !strings.Contains(page, "scope=read%20describe%20book%20clock") {
		t.Errorf("page %s", page)
	}
	res, text := f.browse(page)
	if !strings.Contains(text, "Verbunden") || !strings.Contains(text, "<svg") {
		t.Errorf("the browser shows %s", text)
	}
	if res.Request.URL.RequestURI() != "/done" {
		t.Errorf("the code is still in the address: %s", res.Request.URL)
	}
	if h := res.Header; h.Get("Cache-Control") != "no-store" || h.Get("Referrer-Policy") != "no-referrer" ||
		!strings.HasPrefix(h.Get("Content-Security-Policy"), "default-src 'none'") {
		t.Errorf("header %v", h)
	}
	f.ends(Done)
	if len(f.granted) != 1 || f.granted[0].Server != f.url || !strings.HasPrefix(f.granted[0].Key, "atk_") {
		t.Fatalf("granted %+v", f.granted)
	}
	// The port closes when the browser has its page.
	for range 200 {
		if _, err := http.Get(callback); err != nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("the port is still open")
}

func TestRefused(t *testing.T) {
	f := setup(t)
	f.acta.Set(func(s *actatest.Server) { s.Refuse = true })
	page, _ := f.start()
	if _, text := f.browse(page); !strings.Contains(text, "Du hast abgelehnt") {
		t.Errorf("the browser shows %s", text)
	}
	if st := f.ends(Failed); !strings.Contains(st.Error, "abgelehnt") || st.KeyOnly || len(f.granted) > 0 {
		t.Errorf("%+v, granted %+v", st, f.granted)
	}
}

func TestOnlyTheRightAnswerEndsIt(t *testing.T) {
	f := setup(t)
	page, callback := f.start()
	for _, address := range []string{
		callback + "?error=access_denied&state=wrong",
		callback + "?code=x",
		strings.Replace(callback, "/callback", "/done", 1),
		strings.Replace(callback, "/callback", "/", 1),
	} {
		if res, _ := f.browse(address); res.StatusCode < 400 {
			t.Errorf("%s: %d", address, res.StatusCode)
		}
	}
	u, _ := url.Parse(page)
	good := callback + "?error=access_denied&state=" + u.Query().Get("state")
	foreign, _ := http.NewRequest("GET", good, nil)
	foreign.Host = "evil.example"
	post, _ := http.NewRequest("POST", good, nil)
	for _, r := range []*http.Request{foreign, post} {
		res, err := http.DefaultClient.Do(r)
		if err != nil || res.StatusCode != http.StatusForbidden {
			t.Errorf("%s to %s: %v, %v", r.Method, r.Host, res, err)
		}
	}
	if st := f.State(); st.Phase != Waiting {
		t.Fatalf("a wrong answer ended it: %+v", st)
	}
	f.browse(page)
	f.ends(Done)
}

func TestAnswerOfAnotherServer(t *testing.T) {
	f := setup(t)
	page, callback := f.start()
	u, _ := url.Parse(page)
	f.browse(callback + "?code=x&iss=https://evil.example&state=" + u.Query().Get("state"))
	if st := f.ends(Failed); !strings.Contains(st.Error, "anderen Server") {
		t.Errorf("%+v", st)
	}
}

func TestTextFromOutsideIsText(t *testing.T) {
	f := setup(t)
	page, callback := f.start()
	u, _ := url.Parse(page)
	_, text := f.browse(callback + "?error=x&error_description=%3Cscript%3E&state=" + u.Query().Get("state"))
	if strings.Contains(text, "<script>") || !strings.Contains(text, "&lt;script&gt;") {
		t.Errorf("the browser shows %s", text)
	}
}

func TestServerWithoutSignIn(t *testing.T) {
	f := setup(t)
	f.acta.Set(func(s *actatest.Server) { s.TooOld = true })
	if st := f.Start(f.url); st.Phase != Failed || !st.KeyOnly || !strings.Contains(st.Error, "zu alt") {
		t.Errorf("%+v", st)
	}
	if len(f.opened) > 0 {
		t.Error("the browser opened")
	}
}

func TestItEndsByItself(t *testing.T) {
	f := setup(t)
	f.limit = 300 * time.Millisecond
	_, callback := f.start()
	if st := f.ends(Failed); !strings.Contains(st.Error, "nicht abgeschlossen") {
		t.Errorf("%+v", st)
	}
	time.Sleep(100 * time.Millisecond)
	if _, err := http.Get(callback); err == nil {
		t.Error("the port is still open")
	}
}

func TestOneAtATime(t *testing.T) {
	f := setup(t)
	first, _ := f.start()
	second, _ := f.start()
	time.Sleep(100 * time.Millisecond)
	if _, err := http.Get(first); err == nil {
		t.Error("the first one still takes an answer")
	}
	f.browse(second)
	f.ends(Done)

	f.start()
	if st := f.Cancel(); st != (State{Phase: Idle}) {
		t.Errorf("after the cancel: %+v", st)
	}
	if len(f.granted) != 1 {
		t.Errorf("granted %+v", f.granted)
	}
}

func TestWithoutBrowser(t *testing.T) {
	f := setup(t)
	f.open = func(string) error { return errors.New("kein Browser") }
	st := f.Start(f.url)
	if st.Phase != Waiting || !strings.HasPrefix(st.Address, "http://127.0.0.1:") || strings.Contains(st.Address, "state") {
		t.Fatalf("%+v", st)
	}
	if _, text := f.browse(st.Address); !strings.Contains(text, "Verbunden") {
		t.Errorf("the browser shows %s", text)
	}
	f.ends(Done)
}

func TestReopenAlsoSaysWhere(t *testing.T) {
	f := setup(t)
	page, _ := f.start()
	st := f.Reopen()
	if again := <-f.opened; again != page || st.Address == "" {
		t.Errorf("opened %s, %+v", again, st)
	}
	u, _ := url.Parse(page)
	known, _ := json.Marshal(st)
	if strings.Contains(string(known), u.Query().Get("state")) {
		t.Errorf("the page learns the state: %s", known)
	}
}

func TestKeyThatNobodyTakesGoesBack(t *testing.T) {
	f := setup(t)
	f.accept = func(context.Context, Grant) error { return errors.New("Es warten noch Buchungen.") }
	page, _ := f.start()
	if _, text := f.browse(page); !strings.Contains(text, "Es warten noch Buchungen.") {
		t.Errorf("the browser shows %s", text)
	}
	f.ends(Failed)
	for range 200 {
		if len(f.acta.SignedIn()) == 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("the key still works")
}
