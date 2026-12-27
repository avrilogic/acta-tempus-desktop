package actatest

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
)

// signIns is the part of the server at which a person signs in for the
// program. Nobody is asked: the page says yes at once.
type signIns struct {
	// Refuse says no instead.
	Refuse bool
	// TooOld: the server knows neither how to sign in nor questions of agents.
	TooOld bool
	// Issuer is what the server calls itself, if not the address of the call.
	Issuer string
	// Revoked lists the keys that were given back.
	Revoked []string

	codes map[string]code
	keys  map[string]string // the devices
}

type code struct{ redirect, challenge, device string }

// Forget ends everything that was signed in, as in the settings of ActaTempus.
// It runs inside Set.
func (s *Server) Forget() { s.keys = nil }

// SignedIn lists the devices that have a key from signing in.
func (s *Server) SignedIn() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []string{}
	for _, device := range s.keys {
		out = append(out, device)
	}
	return out
}

func (s *Server) takes(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.knows(key)
}

func (s *Server) knows(key string) bool { return key == Key || s.keys[key] != "" }

// signIn answers what belongs to signing in; false is for everything else.
func (s *Server) signIn(w http.ResponseWriter, r *http.Request) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.TooOld {
		return false
	}
	issuer := s.Issuer
	if issuer == "" {
		issuer = "http://" + r.Host
	}
	switch r.Method + " " + r.URL.Path {
	case "GET /.well-known/oauth-authorization-server":
		answer(w, http.StatusOK, map[string]any{
			"issuer":                           issuer,
			"authorization_endpoint":           issuer + "/authorize",
			"token_endpoint":                   issuer + "/oauth/token",
			"revocation_endpoint":              issuer + "/oauth/revoke",
			"code_challenge_methods_supported": []string{"S256"},
		})
	case "GET /authorize":
		s.authorize(w, r, issuer)
	case "POST /oauth/token":
		s.token(w, r)
	case "POST /oauth/revoke":
		key := r.PostFormValue("token")
		delete(s.keys, key)
		s.Revoked = append(s.Revoked, key)
		answer(w, http.StatusOK, map[string]any{})
	default:
		return false
	}
	return true
}

func (s *Server) authorize(w http.ResponseWriter, r *http.Request, issuer string) {
	q := r.URL.Query()
	back, err := url.Parse(q.Get("redirect_uri"))
	if err != nil || back.Scheme != "http" || back.Hostname() != "127.0.0.1" || q.Get("client_id") != "acta-tempus-desktop" ||
		q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" ||
		q.Get("scope") != "read describe book clock" || q.Get("device") == "" {
		http.Error(w, "Diese Anfrage ist unvollständig.", http.StatusBadRequest)
		return
	}
	out := url.Values{"state": {q.Get("state")}, "iss": {issuer}}
	if s.Refuse {
		out.Set("error", "access_denied")
	} else {
		if s.codes == nil {
			s.codes = map[string]code{}
		}
		c := rand.Text()
		s.codes[c] = code{q.Get("redirect_uri"), q.Get("code_challenge"), q.Get("device")}
		out.Set("code", c)
	}
	back.RawQuery = out.Encode()
	http.Redirect(w, r, back.String(), http.StatusFound)
}

func (s *Server) token(w http.ResponseWriter, r *http.Request) {
	name := r.PostFormValue("code")
	c, ok := s.codes[name]
	delete(s.codes, name) // it counts once, right or wrong
	sum := sha256.Sum256([]byte(r.PostFormValue("code_verifier")))
	if !ok || r.PostFormValue("grant_type") != "authorization_code" || r.PostFormValue("client_id") != "acta-tempus-desktop" ||
		r.PostFormValue("redirect_uri") != c.redirect || base64.RawURLEncoding.EncodeToString(sum[:]) != c.challenge {
		answer(w, http.StatusBadRequest, map[string]any{"error": "invalid_grant", "error_description": "Der Code gilt nicht."})
		return
	}
	if s.keys == nil {
		s.keys = map[string]string{}
	}
	key := "atk_" + strings.ToLower(rand.Text())
	s.keys[key] = c.device
	answer(w, http.StatusOK, map[string]any{"access_token": key, "token_type": "Bearer", "expires_in": 7776000,
		"scope": "read describe book clock"})
}

func answer(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
