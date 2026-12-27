package signin

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"screen-dvr/internal/acta"
)

const (
	callbackPath = "/callback"
	donePath     = "/done"
	// lingers is how long the browser has to fetch its last page.
	lingers = 5 * time.Second
)

// errRefused: the person said no in the browser.
var errRefused = errors.New("Du hast die Verbindung im Browser abgelehnt.")

// attempt is one sign-in, from the click to the last page in the browser.
type attempt struct {
	ctx    context.Context // ends with the attempt
	cancel context.CancelFunc
	accept func(ctx context.Context, g Grant) error

	// Written before ready, only read after that.
	ready    atomic.Bool
	asked    string
	server   *acta.SignIn
	state    string
	verifier string
	host     string // of the listener
	handPath string
	page     string // the page of ActaTempus
	http     *http.Server

	answer   sync.Once
	answered chan struct{}
	err      error // read it after answered
	seen     sync.Once
	shown    chan struct{}
}

// secret returns 32 random bytes, fit for an address.
func secret() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // never fails, it would end the program
	return base64.RawURLEncoding.EncodeToString(b)
}

// listen finds out where to sign in and waits on a port for the answer.
func (a *attempt) listen(address, version string) error {
	server, err := acta.FindSignIn(a.ctx, address, version)
	if err != nil {
		return err
	}
	// Only this computer reaches the port, so the firewall does not ask.
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	a.asked, a.server = address, server
	a.state, a.verifier, a.handPath = secret(), secret(), "/"+rand.Text()
	a.host = ln.Addr().String()
	challenge := sha256.Sum256([]byte(a.verifier))
	device, _ := os.Hostname()
	a.page = server.Page(a.redirect(), a.state, base64.RawURLEncoding.EncodeToString(challenge[:]), device)
	a.answered, a.shown = make(chan struct{}), make(chan struct{})
	a.http = &http.Server{Handler: a, ReadHeaderTimeout: 5 * time.Second, ErrorLog: log.New(io.Discard, "", 0)}
	a.ready.Store(true)
	go func() { _ = a.http.Serve(ln) }()
	return nil
}

func (a *attempt) redirect() string { return "http://" + a.host + callbackPath }

// byHand is an address for the person to open. It leads to the page and,
// unlike that one, gives nothing away.
func (a *attempt) byHand() string { return "http://" + a.host + a.handPath }

// linger waits until the browser has its last page.
func (a *attempt) linger() {
	select {
	case <-a.shown:
	case <-time.After(lingers):
	}
}

func (a *attempt) close() {
	a.cancel()
	ctx, cancel := context.WithTimeout(context.Background(), lingers)
	defer cancel()
	_ = a.http.Shutdown(ctx)
	_ = a.http.Close()
}

func (a *attempt) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// A foreign name that points here is a web page that tries its luck.
	if r.Host != a.host || r.Method != http.MethodGet {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	switch r.URL.Path {
	case a.handPath:
		protect(w)
		http.Redirect(w, r, a.page, http.StatusFound)
	case callbackPath:
		a.callback(w, r)
	case donePath:
		a.done(w, r)
	default:
		http.NotFound(w, r)
	}
}

// callback takes the answer that the browser brings.
func (a *attempt) callback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(a.state)) != 1 {
		// Not ours. Whoever sent it must not end the one that is under way.
		render(w, http.StatusForbidden, view{
			Title: "Nicht verbunden",
			Text:  "Diese Antwort gehört zu keiner laufenden Anmeldung. Bitte melde dich in ActaTempus Desktop noch einmal an.",
		})
		return
	}
	// The browser may ask twice; the code counts once.
	a.answer.Do(func() {
		a.err = a.take(q)
		close(a.answered)
	})
	// The code leaves the address bar and the history.
	protect(w)
	http.Redirect(w, r, donePath, http.StatusSeeOther)
}

// take turns the answer into a key and hands it on.
func (a *attempt) take(q url.Values) error {
	switch {
	case q.Has("iss") && q.Get("iss") != a.server.Issuer:
		return errors.New("Die Antwort kam von einem anderen Server. Bitte melde dich noch einmal an.")
	case q.Get("error") == "access_denied":
		return errRefused
	case q.Has("error"):
		return errors.New("ActaTempus hat die Anmeldung nicht angenommen: " + reason(q))
	}
	key, err := a.server.Redeem(a.ctx, q.Get("code"), a.redirect(), a.verifier)
	if err != nil {
		return err
	}
	err = a.accept(a.ctx, Grant{Asked: a.asked, Server: a.server.Issuer, Key: key})
	if err != nil {
		go func() { // nobody uses the key
			ctx, cancel := context.WithTimeout(context.Background(), giveBackTimeout)
			defer cancel()
			_ = a.server.GiveBack(ctx, key)
		}()
	}
	return err
}

func reason(q url.Values) string {
	text := q.Get("error_description")
	if text == "" {
		text = q.Get("error")
	}
	if r := []rune(text); len(r) > 200 {
		text = string(r[:200]) + "…"
	}
	return text
}

// done shows how it went.
func (a *attempt) done(w http.ResponseWriter, r *http.Request) {
	select {
	case <-a.answered:
	default:
		http.NotFound(w, r)
		return
	}
	defer a.seen.Do(func() { close(a.shown) })
	switch {
	case a.err == nil:
		render(w, http.StatusOK, view{Title: "Verbunden", Text: "Du kannst dieses Fenster schließen. Weiter geht es in ActaTempus Desktop."})
	case errors.Is(a.err, errRefused):
		render(w, http.StatusOK, view{Title: "Nicht verbunden", Text: "Du hast abgelehnt. Du kannst dieses Fenster schließen."})
	default:
		render(w, http.StatusOK, view{Title: "Das hat nicht geklappt", Text: a.err.Error(),
			More: "Du kannst dieses Fenster schließen und es in ActaTempus Desktop noch einmal versuchen."})
	}
}
