// Command dvr-dev serves the web UI and its interface to a browser on this
// computer, for working on the UI. It records nothing, keeps the API key in
// memory only and can stand in for ActaTempus.
//
//	go run ./cmd/dvr-dev -dir dev-data -demo -fake
//	cd webui && npm run dev      # forwards /api/ to it
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net"
	"net/http"
	"path/filepath"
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
	flag.Parse()

	file := filepath.Join(*dir, state.ConfigFile)
	cfg, err := config.Load(file)
	if err != nil {
		log.Printf("ohne %s: %v", file, err)
	}
	cfg.OutputDir = *dir
	keys := &memoryKey{}
	mux := http.NewServeMux()
	if *fake {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			log.Fatal(err)
		}
		stand := &actatest.Server{}
		go func() { log.Fatal(http.Serve(ln, stand)) }()
		// For trying things out: /api/dev?down=1 cuts the connection, ?clock=1
		// records working time with the Stempeluhr.
		mux.HandleFunc("GET /api/dev", func(_ http.ResponseWriter, r *http.Request) {
			stand.Set(func(s *actatest.Server) {
				s.Down, s.Clock = r.URL.Query().Get("down") == "1", r.URL.Query().Get("clock") == "1"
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
	if n, err := db.Backfill(5 * time.Minute); err != nil {
		log.Fatal(err)
	} else if n > 0 {
		eventlog.Add("Zeiten aus alten Aufnahmen geschätzt: %d Abschnitte", n)
	}
	programs.Fill()

	server := api.New("dev", file, keys, noHost{})
	go server.Clock.Run(context.Background())
	mux.Handle("/api/", server.Handler())
	mux.Handle("/", webui.Handler())
	addr := "127.0.0.1:" + *port
	log.Printf("http://%s", addr)
	log.Fatal(http.ListenAndServe(addr, localOnly(mux)))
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

type noHost struct{}

var errDesktop = errors.New("Das geht nur im Programm, nicht im Browser.")

func (noHost) Autostart() (bool, error)          { return false, nil }
func (noHost) SetAutostart(bool) error           { return errDesktop }
func (noHost) PickFolder(string) (string, error) { return "", errDesktop }
func (noHost) OpenFolder(string) error           { return errDesktop }
func (noHost) OpenURL(string) error              { return errDesktop }
