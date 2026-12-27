package api

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"screen-dvr/internal/acta/actatest"
	"screen-dvr/internal/config"
	"screen-dvr/internal/share"
	"screen-dvr/internal/signin"
	"screen-dvr/internal/state"
)

func (f *fixture) share(on bool) (v shareView, code int) {
	f.t.Helper()
	code = f.call("PUT", "/api/acta/share", map[string]bool{"on": on}, &v)
	return v, code
}

func TestSharingEndsWithTheConnection(t *testing.T) {
	f, _ := setupSignIn(t)
	if _, code := f.share(true); code != 400 || state.Config().ActaShareDay {
		t.Fatalf("on without a connection: %d", code)
	}
	f.signIn("")
	// Nobody decided yet. A no counts, and the program does not ask again.
	var v shareView
	if f.call("GET", "/api/acta/share", nil, &v); v.On || v.Asked {
		t.Errorf("%+v", v)
	}
	if v, code := f.share(false); code != 200 || v.On || !v.Asked {
		t.Errorf("%d %+v", code, v)
	}
	if v, code := f.share(true); code != 200 || !v.On {
		t.Fatalf("%d %+v", code, v)
	}
	if saved, err := config.Load(f.file); err != nil || !saved.ActaShareDay || !saved.ActaShareAsked {
		t.Errorf("not saved: %v", err)
	}
	f.call("PUT", "/api/config", map[string]any{"intervalSeconds": 5}, nil)
	if !state.Config().ActaShareDay {
		t.Error("the other settings switched it off")
	}

	// The same person at the same server.
	if st := f.signIn(""); st.Phase != signin.Done || !state.Config().ActaShareDay {
		t.Errorf("off after signing in again: %+v", st)
	}
	// Another person there.
	f.acta.Set(func(s *actatest.Server) { s.Person = "Mia Beispiel" })
	if st := f.signIn(""); st.Phase != signin.Done || state.Config().ActaShareDay || state.Config().ActaShareAsked {
		t.Errorf("still on for another person: %+v", st)
	}

	// Another server.
	f.share(true)
	srv := httptest.NewServer(&actatest.Server{Person: "Mia Beispiel"})
	defer srv.Close()
	enter := map[string]string{"url": srv.URL, "key": actatest.Key}
	if code := f.call("PUT", "/api/acta", enter, nil); code != 200 || state.Config().ActaShareDay {
		t.Errorf("%d, still on for another server", code)
	}

	// Disconnected, and connected as before.
	f.share(true)
	f.call("DELETE", "/api/acta", nil, nil)
	f.call("PUT", "/api/acta", enter, nil)
	if saved, err := config.Load(f.file); err != nil || saved.ActaShareDay || saved.ActaShareAsked || state.Config().ActaShareDay {
		t.Errorf("on again after disconnecting: %v", err)
	}
}

func TestSharingFollowsTheSwitch(t *testing.T) {
	f := setup(t)
	f.keys.key = actatest.Key
	day, _ := work(t, 9, "screen-dvr")
	server := New("test", f.file, f.keys, noHost{})
	f.api = server.Handler()
	ctx, cancel := context.WithCancel(context.Background())
	over := make(chan struct{})
	go func() { defer close(over); server.Share.Run(ctx) }()
	t.Cleanup(func() { cancel(); <-over })

	ask := func(patience time.Duration) bool {
		ctx, cancel := context.WithTimeout(context.Background(), patience)
		defer cancel()
		_, err := f.acta.Ask(ctx, day, "Claude")
		return err == nil
	}
	f.share(true)
	if !ask(5 * time.Second) {
		t.Fatal("no answer")
	}
	var v shareView
	f.eventually("the page knows who read", func() bool {
		f.call("GET", "/api/acta/share", nil, &v)
		return v.Last != nil && v.Last.By == "Claude"
	})
	f.share(false)
	if ask(100 * time.Millisecond) {
		t.Error("answered while it was off")
	}
	if _, err := server.sharing(); err != share.ErrOff {
		t.Errorf("%v", err)
	}
}
