package acta

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	// clientID is how ActaTempus knows this program.
	clientID = "acta-tempus-desktop"
	// scope is every right that the program can make use of.
	scope = RightRead + " " + RightDescribe + " " + RightBook + " " + RightClock

	signInPath = "/.well-known/oauth-authorization-server"
	// signInTimeout bounds one call; the person waits in front of the browser.
	signInTimeout = 15 * time.Second
)

// ErrNoSignIn says that a server does not offer to sign in from a program. A
// key made by hand still works there.
var ErrNoSignIn = errors.New("Hier geht das Anmelden im Browser nicht: Dieses ActaTempus ist zu alt dafür, " +
	"oder die Adresse stimmt nicht. Mit einem API-Schlüssel geht es trotzdem.")

// SignIn is where a server lets a person sign in for this program: OAuth 2.1
// with PKCE, described as in RFC 8414. What comes out is an ordinary API key.
type SignIn struct {
	// Issuer is the address of the server. The one that was asked may only
	// lead there.
	Issuer string

	authorize, token, revoke *url.URL
	agent                    string
}

// FindSignIn asks a server where to sign in.
func FindSignIn(ctx context.Context, address, version string) (*SignIn, error) {
	base, err := baseOf(address)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+signInPath, nil)
	if err != nil {
		return nil, err
	}
	s := &SignIn{agent: agentName(version)}
	status, data, err := s.send(req, func(next *http.Request, before []*http.Request) error {
		// Over an open way anybody could name another server.
		if !isSafe(next.URL) || len(before) >= 5 {
			return errors.New("die Weiterleitung führt an keine sichere Adresse")
		}
		return nil
	})
	switch {
	case err != nil:
		return nil, err
	case status == http.StatusTooManyRequests || status >= 500:
		return nil, fmt.Errorf("ActaTempus antwortet gerade nicht richtig (HTTP %d). Bitte versuch es später noch einmal.", status)
	case status != http.StatusOK:
		return nil, ErrNoSignIn
	}
	var found struct {
		Issuer    string `json:"issuer"`
		Authorize string `json:"authorization_endpoint"`
		Token     string `json:"token_endpoint"`
		Revoke    string `json:"revocation_endpoint"`
	}
	if json.Unmarshal(data, &found) != nil || found.Issuer == "" {
		return nil, ErrNoSignIn
	}
	issuer, err := url.Parse(found.Issuer)
	if err != nil || issuer.Host == "" || !isSafe(issuer) {
		return nil, errMismatch
	}
	s.Issuer = found.Issuer
	for _, e := range []struct {
		address string
		into    **url.URL
	}{{found.Authorize, &s.authorize}, {found.Token, &s.token}, {found.Revoke, &s.revoke}} {
		u, err := url.Parse(e.address)
		if err != nil || !strings.EqualFold(origin(u), origin(issuer)) {
			return nil, errMismatch
		}
		*e.into = u
	}
	return s, nil
}

var errMismatch = errors.New("Was dieser Server über das Anmelden sagt, passt nicht zu seiner Adresse.")

// Page is the address at which the person allows the program to connect. The
// answer goes to redirect.
func (s *SignIn) Page(redirect, state, challenge, device string) string {
	page := *s.authorize
	q := page.Query()
	q.Set("response_type", "code")
	q.Set("client_id", clientID)
	q.Set("redirect_uri", redirect)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	q.Set("state", state)
	q.Set("scope", scope)
	q.Set("device", device)
	page.RawQuery = strings.ReplaceAll(q.Encode(), "+", "%20")
	return page.String()
}

// Redeem turns the code that came back from the page into a key.
func (s *SignIn) Redeem(ctx context.Context, code, redirect, verifier string) (string, error) {
	status, data, err := s.post(ctx, s.token, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {redirect},
		"client_id":     {clientID},
		"code_verifier": {verifier},
	})
	if err != nil {
		return "", err
	}
	var answer struct {
		Key         string `json:"access_token"`
		Type        string `json:"token_type"`
		Error       string `json:"error"`
		Description string `json:"error_description"`
	}
	_ = json.Unmarshal(data, &answer)
	switch {
	case status == http.StatusOK && answer.Key != "" && strings.EqualFold(answer.Type, "Bearer"):
		return answer.Key, nil
	case answer.Error == "invalid_grant":
		return "", errors.New("Diese Anmeldung ist schon abgelaufen. Bitte melde dich noch einmal an.")
	case answer.Description != "":
		return "", errors.New("ActaTempus hat die Anmeldung nicht angenommen: " + answer.Description)
	}
	return "", fmt.Errorf("ActaTempus hat die Anmeldung nicht angenommen (HTTP %d).", status)
}

// GiveBack makes a key from signing in worthless.
func (s *SignIn) GiveBack(ctx context.Context, key string) error {
	status, _, err := s.post(ctx, s.revoke, url.Values{"token": {key}, "client_id": {clientID}})
	if err == nil && status != http.StatusOK {
		err = fmt.Errorf("ActaTempus antwortet mit HTTP %d.", status)
	}
	return err
}

// GiveBack makes a key worthless that came from signing in at server.
func GiveBack(ctx context.Context, server, key, version string) error {
	s, err := FindSignIn(ctx, server, version)
	if err != nil {
		return err
	}
	if s.Issuer != server {
		return fmt.Errorf("Unter %s antwortet jetzt %s.", server, s.Issuer)
	}
	return s.GiveBack(ctx, key)
}

func (s *SignIn) post(ctx context.Context, to *url.URL, form url.Values) (status int, data []byte, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, to.String(), strings.NewReader(form.Encode()))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	// Neither a code nor a key follows a redirect.
	return s.send(req, func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse })
}

func (s *SignIn) send(req *http.Request, redirect func(*http.Request, []*http.Request) error) (status int, data []byte, err error) {
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", s.agent)
	res, err := (&http.Client{Timeout: signInTimeout, CheckRedirect: redirect}).Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("ActaTempus ist nicht erreichbar: %w", cause(err))
	}
	defer res.Body.Close()
	data, err = io.ReadAll(io.LimitReader(res.Body, 1<<16))
	if err != nil {
		return 0, nil, fmt.Errorf("Die Antwort von ActaTempus brach ab: %w", cause(err))
	}
	return res.StatusCode, data, nil
}
