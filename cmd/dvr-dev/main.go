// Command dvr-dev serves the web UI and its interface to a browser on this
// computer, for working on the UI. It records nothing, keeps the API key in
// memory only and can stand in for ActaTempus.
//
//	go run ./cmd/dvr-dev -dir dev-data -demo -fake
//	cd webui && npm run dev      # forwards /api/ to it
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"log"
	"net"
	"net/http"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"screen-dvr/internal/acta/actatest"
	"screen-dvr/internal/api"
	"screen-dvr/internal/config"
	"screen-dvr/internal/db"
	"screen-dvr/internal/eventlog"
	"screen-dvr/internal/programs"
	"screen-dvr/internal/state"
	"screen-dvr/internal/webui"
)

func main() {
	dir := flag.String("dir", "dev-data", "Ordner mit recorder.db und config.yaml")
	port := flag.String("port", "8830", "Port auf 127.0.0.1")
	fake := flag.Bool("fake", false, "ActaTempus nachbilden, mit Schlüssel "+actatest.Key)
	demo := flag.Bool("demo", false, "eine leere Datenbank mit erfundenen Tagen füllen")
	browser := flag.Bool("browser", true, "Adressen im Browser öffnen; ohne zeigt die Oberfläche beim Anmelden die Adresse")
	flag.Parse()

	file := filepath.Join(*dir, state.ConfigFile)
	cfg, err := config.Load(file)
	if err != nil {
		log.Printf("ohne %s: %v", file, err)
	}
	cfg.OutputDir = *dir
	keys := &memoryKey{}
	mux := http.NewServeMux()
	var stand *actatest.Server
	if *fake {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			log.Fatal(err)
		}
		stand = &actatest.Server{}
		go func() { log.Fatal(http.Serve(ln, stand)) }()
		// For trying things out: /api/dev?down=1 cuts the connection, ?clock=1
		// records working time with the Stempeluhr. For signing in: ?refuse=1
		// says no, ?old=1 does not know it, ?forget=1 ends what was signed in.
		// ?ask=2026-12-27 is an agent that asks for a day; the page shows the
		// answer.
		mux.HandleFunc("GET /api/dev", func(w http.ResponseWriter, r *http.Request) {
			if day := r.URL.Query().Get("ask"); day != "" {
				ask(w, r, stand, day)
				return
			}
			on := func(name string) bool { return r.URL.Query().Get(name) == "1" }
			stand.Set(func(s *actatest.Server) {
				s.Down, s.Clock, s.Refuse, s.TooOld = on("down"), on("clock"), on("refuse"), on("old")
				if on("forget") {
					s.Forget()
				}
			})
		})
		cfg.ActaURL, keys.key = "http://"+ln.Addr().String(), actatest.Key
	}
	state.SetConfig(cfg)
	if err := db.Open(*dir); err != nil {
		log.Fatal(err)
	}
	if n, _, err := db.Stats(); *demo && err == nil && n == 0 {
		if err := fillDemo(); err != nil {
			log.Fatal(err)
		}
	}
	if *demo && stand != nil {
		if err := bookDemo(stand); err != nil {
			log.Fatal(err)
		}
	}
	if n, err := db.Backfill(5 * time.Minute); err != nil {
		log.Fatal(err)
	} else if n > 0 {
		eventlog.Add("Zeiten aus alten Aufnahmen geschätzt: %d Abschnitte", n)
	}
	programs.Fill()

	server := api.New("dev", file, keys, noHost{browser: *browser})
	go server.Clock.Run(context.Background())
	go server.Share.Run(context.Background())
	mux.Handle("/api/", server.Handler())
	mux.Handle("/", webui.Handler())
	addr := "127.0.0.1:" + *port
	log.Printf("http://%s", addr)
	log.Fatal(http.ListenAndServe(addr, localOnly(mux)))
}

func ask(w http.ResponseWriter, r *http.Request, stand *actatest.Server, day string) {
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	answer, err := stand.Ask(ctx, day, "Claude (Laptop)")
	if err != nil {
		http.Error(w, "Der Rechner hat nicht geantwortet.", http.StatusGatewayTimeout)
		return
	}
	var out bytes.Buffer
	_ = json.Indent(&out, answer, "", "  ")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = out.WriteTo(w)
}

// localOnly refuses a foreign Host, so a web page cannot reach the recordings
// through a name that it points at 127.0.0.1.
func localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil || (host != "127.0.0.1" && host != "localhost") {
			http.Error(w, "nur lokal", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type memoryKey struct {
	mu  sync.Mutex
	key string
}

func (m *memoryKey) Get() (string, error) { m.mu.Lock(); defer m.mu.Unlock(); return m.key, nil }
func (m *memoryKey) Set(k string) error   { m.mu.Lock(); defer m.mu.Unlock(); m.key = k; return nil }
func (m *memoryKey) Delete() error        { return m.Set("") }

// noHost does without the program around the pages. Only addresses open.
type noHost struct{ browser bool }

var errDesktop = errors.New("Das geht nur im Programm, nicht im Browser.")

func (noHost) Autostart() (bool, error)          { return false, nil }
func (noHost) SetAutostart(bool) error           { return errDesktop }
func (noHost) PickFolder(string) (string, error) { return "", errDesktop }
func (noHost) OpenFolder(string) error           { return errDesktop }
func (noHost) Front()                            {}

func (h noHost) OpenURL(url string) error {
	if !h.browser {
		return errDesktop
	}
	cmd := exec.Command("xdg-open", url)
	if runtime.GOOS == "windows" {
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
