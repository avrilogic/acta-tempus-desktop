package acta

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"screen-dvr/internal/acta/actatest"
)

func TestCodeCountsOnceAndOnlyForItsSignIn(t *testing.T) {
	const back, verifier = "http://127.0.0.1:1/callback", "verifier"
	ctx := context.Background()
	stand := &actatest.Server{}
	srv := httptest.NewServer(stand)
	defer srv.Close()
	s, err := FindSignIn(ctx, srv.URL+"/mcp", "1")
	if err != nil || s.Issuer != srv.URL {
		t.Fatalf("%+v, %v", s, err)
	}
	sum := sha256.Sum256([]byte(verifier))
	stay := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	code := func() string {
		res, err := stay.Get(s.Page(back, "s", base64.RawURLEncoding.EncodeToString(sum[:]), "PC & Co"))
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		to, err := res.Location()
		if err != nil {
			t.Fatal(err)
		}
		return to.Query().Get("code")
	}
	if _, err := s.Redeem(ctx, code(), back, "another"); err == nil {
		t.Error("a wrong verifier got a key")
	}
	if _, err := s.Redeem(ctx, code(), "http://127.0.0.1:2/callback", verifier); err == nil {
		t.Error("another address got a key")
	}
	once := code()
	key, err := s.Redeem(ctx, once, back, verifier)
	if err != nil || stand.SignedIn()[0] != "PC & Co" {
		t.Fatalf("%q, %v, %q", key, err, stand.SignedIn())
	}
	if _, err := s.Redeem(ctx, once, back, verifier); err == nil {
		t.Error("the code counted twice")
	}
	if err := GiveBack(ctx, "http://127.0.0.1:1", key, "1"); err == nil || len(stand.Revoked) > 0 {
		t.Errorf("given back elsewhere: %v", err)
	}
	if err := GiveBack(ctx, srv.URL, key, "1"); err != nil || len(stand.SignedIn()) > 0 {
		t.Errorf("given back: %v, left %q", err, stand.SignedIn())
	}
}

func TestFindSignIn(t *testing.T) {
	about := func(issuer, page, token string) string {
		return `{"issuer":"` + issuer + `","authorization_endpoint":"` + page + `/authorize?lang=de","token_endpoint":"` + token +
			`/token","revocation_endpoint":"` + issuer + `/revoke"}`
	}
	const home = "https://a.example"
	for _, c := range []struct {
		name   string
		status int
		body   string
		want   string
		old    bool
	}{
		{"good", 200, about(home, home, home), "", false},
		{"not there", 404, `{}`, "zu alt", true},
		{"a page", 200, `<!doctype html>`, "zu alt", true},
		{"nothing in it", 200, `{}`, "zu alt", true},
		{"out of order", 502, `<html>`, "HTTP 502", false},
		{"not encrypted", 200, about("http://a.example", "http://a.example", "http://a.example"), "passt nicht", false},
		{"page elsewhere", 200, about(home, "https://evil.example", home), "passt nicht", false},
		{"token elsewhere", 200, about(home, home, "https://a.example.evil.example"), "passt nicht", false},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(c.status)
			_, _ = io.WriteString(w, c.body)
		}))
		s, err := FindSignIn(context.Background(), srv.URL, "1")
		srv.Close()
		if (err == nil) != (c.want == "") || (err != nil && !strings.Contains(err.Error(), c.want)) || errors.Is(err, ErrNoSignIn) != c.old {
			t.Errorf("%s: %v", c.name, err)
		}
		if err == nil {
			u, _ := url.Parse(s.Page("r", "s", "c", "d"))
			if q := u.Query(); q.Get("lang") != "de" || q.Get("device") != "d" {
				t.Errorf("%s: page %s", c.name, u)
			}
		}
	}
}

func TestFindSignInFollowsOnlySafeRedirects(t *testing.T) {
	stand := httptest.NewServer(&actatest.Server{})
	defer stand.Close()
	for to, ok := range map[string]bool{stand.URL: true, "http://a.example": false} {
		old := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, to+r.URL.Path, http.StatusPermanentRedirect)
		}))
		s, err := FindSignIn(context.Background(), old.URL, "1")
		old.Close()
		if (err == nil) != ok || (ok && s.Issuer != stand.URL) {
			t.Errorf("to %s: %+v, %v", to, s, err)
		}
	}
}
