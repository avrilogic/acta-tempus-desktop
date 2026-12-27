package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"screen-dvr/internal/acta/actatest"
	"screen-dvr/internal/config"
	"screen-dvr/internal/signin"
	"screen-dvr/internal/state"
)

// browserHost opens a page as the browser of the person would.
type browserHost struct {
	noHost
	front chan struct{}
}

func (browserHost) OpenURL(url string) error {
	go func() {
		if res, err := http.Get(url); err == nil {
			_, _ = io.Copy(io.Discard, res.Body)
			res.Body.Close()
		}
	}()
	return nil
}

func (h browserHost) Front() { h.front <- struct{}{} }

func setupSignIn(t *testing.T) (*fixture, browserHost) {
	f := setup(t)
	host := browserHost{front: make(chan struct{}, 8)}
	server := New("test", f.file, f.keys, host)
	t.Cleanup(func() { server.signin.Cancel() })
	f.api = server.Handler()
	return f, host
}

// signIn signs in at an address, "" for the one of the settings.
func (f *fixture) signIn(url string) signin.State {
	f.t.Helper()
	var st signin.State
	if code := f.call("POST", "/api/acta/signin", map[string]string{"url": url}, &st); code != 200 {
		f.t.Fatalf("start: %d", code)
	}
	f.eventually("the sign-in ends", func() bool {
		f.call("GET", "/api/acta/signin", nil, &st)
		return st.Phase != signin.Waiting
	})
	return st
}

func (f *fixture) eventually(what string, is func() bool) {
	f.t.Helper()
	for range 300 {
		if is() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	f.t.Fatalf("not so: %s", what)
}

func TestSignInAndDisconnect(t *testing.T) {
	f, host := setupSignIn(t)
	if st := f.signIn(""); st.Phase != signin.Done {
		t.Fatalf("%+v", st)
	}
	select {
	case <-host.front:
	case <-time.After(time.Second):
		t.Error("the window stayed where it was")
	}
	var v actaView
	if f.call("GET", "/api/acta", nil, &v); !v.SignedIn || !v.CanBook || v.URL != f.url {
		t.Errorf("%+v", v)
	}
	if saved, err := config.Load(f.file); err != nil || !saved.ActaSignedIn {
		t.Errorf("config %+v, %v", saved, err)
	}

	// A second sign-in gives the first key back.
	first := f.keys.key
	f.signIn("")
	f.eventually("the first key is given back", func() bool { return slices.Equal(f.revoked(), []string{first}) })

	second := f.keys.key
	if code := f.call("DELETE", "/api/acta", nil, nil); code != 200 || f.keys.key != "" || state.Config().ActaSignedIn {
		t.Errorf("disconnect: %d, key %q", code, f.keys.key)
	}
	f.eventually("the second key is given back", func() bool { return slices.Equal(f.revoked(), []string{first, second}) })
}

func (f *fixture) revoked() (keys []string) {
	f.acta.Set(func(s *actatest.Server) { keys = slices.Clone(s.Revoked) })
	return keys
}

func TestEnteredKeyIsNeverGivenBack(t *testing.T) {
	f, _ := setupSignIn(t)
	enter := map[string]string{"url": f.url, "key": actatest.Key}
	f.call("PUT", "/api/acta", enter, nil)
	f.call("DELETE", "/api/acta", nil, nil)
	f.call("PUT", "/api/acta", enter, nil)
	if st := f.signIn(""); st.Phase != signin.Done || !state.Config().ActaSignedIn {
		t.Fatalf("%+v", st)
	}
	// One from signing in goes back, also when an entered one replaces it.
	signedIn := f.keys.key
	f.call("PUT", "/api/acta", enter, nil)
	f.eventually("only that one is given back", func() bool { return slices.Equal(f.revoked(), []string{signedIn}) })
	if state.Config().ActaSignedIn {
		t.Error("the entered key counts as signed in")
	}
}

func TestDisconnectWithoutServer(t *testing.T) {
	f, _ := setupSignIn(t)
	f.signIn("")
	cfg := state.Config()
	cfg.ActaURL = "http://127.0.0.1:1"
	state.SetConfig(cfg)
	if code := f.call("DELETE", "/api/acta", nil, nil); code != 200 || f.keys.key != "" {
		t.Errorf("%d, key %q", code, f.keys.key)
	}
}

func TestExpiredSignIn(t *testing.T) {
	f, _ := setupSignIn(t)
	f.signIn("")
	f.acta.Set(func(s *actatest.Server) { s.Forget() })
	f.call("POST", "/api/clock/sync", nil, nil)
	var clock struct{ Expired bool }
	var v actaView
	f.call("GET", "/api/clock", nil, &clock)
	f.call("GET", "/api/acta", nil, &v)
	if !clock.Expired || !v.Expired || !v.HasKey || v.Error == "" {
		t.Errorf("clock %+v, connection %+v", clock, v)
	}
	f.signIn("")
	if f.call("GET", "/api/clock", nil, &clock); clock.Expired {
		t.Error("still expired")
	}
}

func TestOldAddressLeadsToTheNewOne(t *testing.T) {
	f, _ := setupSignIn(t)
	old := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, f.url+r.URL.Path, http.StatusPermanentRedirect)
	}))
	defer old.Close()
	if st := f.signIn(old.URL); st.Phase != signin.Done || state.Config().ActaURL != f.url {
		t.Errorf("%+v, address %s", st, state.Config().ActaURL)
	}
}
