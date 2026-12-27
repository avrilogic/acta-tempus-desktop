// Package desktop is the program on the desktop: the Wails window with the web
// UI, the icon in the notification area, the hotkeys and the autostart.
package desktop

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"screen-dvr/assets"
	"screen-dvr/internal/api"
	"screen-dvr/internal/clock"
	"screen-dvr/internal/eventlog"
	"screen-dvr/internal/export"
	"screen-dvr/internal/share"
	"screen-dvr/internal/state"
	"screen-dvr/internal/version"
	"screen-dvr/internal/webui"
)

const (
	windowName = "main"
	// From before the program got its name; an update has to find it.
	autostartID = "ActaTempusDVR"
	pauseKey    = "Ctrl+Shift+R"
	clockKey    = "Ctrl+Shift+U"

	// AutostartFlag tells the program that Windows started it: it stays in
	// the notification area.
	AutostartFlag = "--autostart"
)

// background is what a window shows until its page is there.
var background = application.NewRGB(0xf7, 0xf9, 0xfc)

// App is the running program.
type App struct {
	app  *application.App
	tray *application.SystemTray
	menu *application.Menu

	clock *clock.Service
	share *share.Service

	mu          sync.Mutex // guards the windows; never wait for it on the main thread
	quickFresh  bool       // the small window was made and not shown yet
	quickHidden time.Time
	quickRest   *time.Timer

	face  sync.Mutex // guards what the tray shows
	ready bool       // the program runs, the tray is there
	mode  state.Mode
	shown string // what the menu was built from
	time  clock.State
}

// New prepares the program. When it runs already, New shows the window of the
// other instance and ends the process.
func New(keys api.KeyStore, onShutdown func()) *App {
	a := &App{}
	server := api.New(version.Version, state.ConfigFile, keys, a)
	a.clock, a.share = server.Clock, server.Share
	mux := http.NewServeMux()
	mux.Handle("/api/", server.Handler())
	mux.Handle("/", webui.Handler())

	a.app = application.New(application.Options{
		Name:        version.Name,
		Description: "Uhr, Kalender und Bildschirmaufzeichnung für ActaTempus",
		LogLevel:    slog.LevelWarn,
		Assets:      application.AssetOptions{Handler: mux, DisableLogging: true},
		OnShutdown:  onShutdown,
		ErrorHandler: func(err error) {
			eventlog.Add("Oberfläche: %v", err)
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID:               "com.jeanavril.actatempusdvr",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) { go a.Open("") },
		},
		Windows: application.WindowsOptions{
			// Closing the window must not end the recording.
			DisableQuitOnLastWindowClosed: true,
			// Beside the recordings, so the portable version leaves nothing
			// behind and the uninstaller finds it.
			WebviewUserDataPath: webviewData(),
		},
	})
	a.buildTray()
	a.listen()
	for key, fn := range map[string]func(){pauseKey: state.TogglePause, clockKey: a.toggleClock} {
		if err := a.app.GlobalShortcut.Register(key, fn); err != nil {
			eventlog.Add("Tastenkürzel %s: %v", key, err)
		}
	}
	state.OnChange(func(s state.Status) {
		a.show()
		a.app.Event.Emit("status", s)
	})
	a.clock.OnChange(func(st clock.State) {
		a.face.Lock()
		a.time = st
		a.face.Unlock()
		a.show()
		a.app.Event.Emit("clock", st)
	})
	return a
}

// listen does what the pages ask for: "open" shows a page in the large window,
// "fit" tells how high the small one has to be.
func (a *App) listen() {
	a.app.Event.On("open", func(e *application.CustomEvent) {
		if page, ok := e.Data.(string); ok {
			a.Open(page)
		}
	})
	a.app.Event.On("fit", func(e *application.CustomEvent) {
		if height, ok := e.Data.(float64); ok {
			a.fitQuick(int(height))
		}
	})
}

func webviewData() string {
	dir, err := filepath.Abs("webview")
	if err != nil {
		return ""
	}
	return dir
}

// Run steers the clock and answers agents until ctx ends and shows the window,
// unless quiet. It blocks until the program ends.
func (a *App) Run(ctx context.Context, quiet bool) error {
	a.app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		a.face.Lock()
		a.ready = true
		a.face.Unlock()
		go a.show()
	})
	go a.clock.Run(ctx)
	go a.share.Run(ctx)
	if !quiet {
		a.Open("")
	}
	return a.app.Run()
}

// Open brings the window to the front at a page; "" leaves an open window on
// the page it shows. The window is made when it is needed and goes away when it
// is closed, so a day of recording does not keep a browser in memory.
func (a *App) Open(page string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if w, ok := a.app.Window.GetByName(windowName); ok {
		if page != "" {
			a.app.Event.Emit("navigate", page)
		}
		w.UnMinimise()
		w.Show()
		w.Focus()
		return
	}
	if page == "" {
		page = "/"
	}
	a.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             windowName,
		Title:            version.Name,
		URL:              page,
		Width:            1280,
		Height:           820,
		MinWidth:         960,
		MinHeight:        620,
		BackgroundColour: background,
		// The page draws the title bar. Windows still moves, docks and maximises
		// the window by it.
		Frameless: true,
		Windows:   application.WindowsWindow{Theme: application.Light, NonClientRegionSupport: true},
	})
}

// Front implements api.Host. The browser is in front then, and Windows lets no
// other program take the focus from it. A window may still go on top of it.
func (a *App) Front() {
	a.Open("")
	a.mu.Lock()
	defer a.mu.Unlock()
	if w, ok := a.app.Window.GetByName(windowName); ok {
		w.SetAlwaysOnTop(true)
		w.SetAlwaysOnTop(false)
	}
}

func (a *App) buildTray() {
	a.menu = a.app.NewMenu()
	a.tray = a.app.SystemTray.New()
	a.tray.SetIcon(assets.TrayRecording)
	a.tray.SetTooltip(version.Name)
	a.fill(clock.State{}, state.Now())
	a.tray.SetMenu(a.menu)
	a.tray.OnClick(func() { go a.toggleQuick() })
}

// fill builds the menu for the state of clock and recorder.
func (a *App) fill(st clock.State, rec state.Status) {
	a.menu.Clear()
	if st.Connected {
		a.menu.Add(ClockText(st)).SetEnabled(false)
		if st.Timer != nil && st.CanBook {
			a.menu.Add("Uhr anhalten und buchen\tStrg+Umschalt+U").OnClick(a.wish(func() error { return a.clock.Stop(time.Time{}) }))
		}
		if st.CanBook && len(st.Recent) > 0 {
			label := "Uhr starten"
			if st.Timer != nil {
				label = "Wechseln zu"
			}
			sub := a.menu.AddSubmenu(label)
			for _, task := range st.Recent {
				sub.Add(taskText(task)).OnClick(a.wish(func() error { return a.clock.Start(task, time.Time{}) }))
			}
		}
		if st.Clock != nil && st.CanClock {
			if st.Clock.In {
				a.menu.Add("Ausstempeln").OnClick(a.wish(a.clock.ClockOut))
			} else {
				a.menu.Add("Einstempeln").OnClick(a.wish(a.clock.ClockIn))
			}
		}
		a.menu.AddSeparator()
	}
	for _, item := range [][2]string{
		{"Mein Tag", "/"}, {"Kalender", "/calendar"}, {"Galerie", "/gallery"}, {"Statistik", "/stats"},
		{"Einstellungen", "/settings"},
	} {
		a.menu.Add(item[0]).OnClick(func(*application.Context) { a.Open(item[1]) })
	}
	a.menu.AddSeparator()
	a.menu.Add(StatusText(rec)).SetEnabled(false)
	label := "Aufnahme pausieren"
	if state.IsPaused() {
		label = "Aufnahme fortsetzen"
	}
	a.menu.Add(label + "\tStrg+Umschalt+R").OnClick(func(*application.Context) { state.TogglePause() })
	a.menu.Add("Als ZIP exportieren").OnClick(func(*application.Context) { export.ZIPAll(state.Config().OutputDir) })
	a.menu.AddSeparator()
	a.menu.Add("Beenden").OnClick(func(*application.Context) { a.app.Quit() })
}

// wish does something with the clock away from the thread of the menu. When it
// does not work the window says why.
func (a *App) wish(fn func() error) func(*application.Context) {
	return func(*application.Context) {
		go func() {
			if err := fn(); err != nil {
				eventlog.Add("Uhr: %v", err)
				a.Open("")
				a.app.Event.Emit("problem", err.Error())
			}
		}()
	}
}

// toggleClock stops the timer, or goes on with the last task.
func (a *App) toggleClock() {
	st, err := a.clock.State()
	switch {
	case err != nil:
		eventlog.Add("Uhr: %v", err)
	case st.Timer != nil:
		a.wish(func() error { return a.clock.Stop(time.Time{}) })(nil)
	case len(st.Recent) > 0:
		a.wish(func() error { return a.clock.Start(st.Recent[0], time.Time{}) })(nil)
	default:
		go a.Open("/")
	}
}

// show puts clock and recorder into the tray.
func (a *App) show() {
	a.face.Lock()
	defer a.face.Unlock()
	if !a.ready {
		return
	}
	st, rec := a.time, state.Now()
	tip := version.Name
	if st.Timer != nil {
		tip += "\n" + ClockText(st)
	}
	a.tray.SetTooltip(tip + "\n" + StatusText(rec))
	if rec.Mode != a.mode {
		a.mode = rec.Mode
		icon := assets.TrayRecording
		if rec.Mode != state.Recording {
			icon = assets.TrayPaused
		}
		a.tray.SetIcon(icon)
	}
	// A menu that is open closes when it is built again, so only when it reads
	// differently: the number of pictures does not count.
	about := rec
	about.Session = 0
	shown := fmt.Sprint(about, st.Connected, st.CanBook, st.CanClock, st.Clock != nil && st.Clock.In, st.Recent)
	if st.Timer != nil {
		shown += fmt.Sprint(st.Timer.Task, st.Timer.Paused)
	}
	if shown != a.shown {
		a.shown = shown
		application.InvokeSync(func() { a.fill(st, rec) })
		a.menu.Update()
	}
}

// ClockText says in one line what the clock does.
func ClockText(st clock.State) string {
	switch t := st.Timer; {
	case t != nil && t.Paused:
		return taskText(t.Task) + ", pausiert"
	case t != nil:
		return taskText(t.Task) + ", seit " + time.UnixMilli(t.Start).Format("15:04")
	case st.Clock != nil && st.Clock.In:
		return "Eingestempelt seit " + time.UnixMilli(st.Clock.Since).Format("15:04")
	case st.Clock != nil:
		return "Ausgestempelt"
	}
	return "Es läuft keine Uhr"
}

// taskText is short enough for a menu, in which & would underline a letter.
func taskText(t clock.Task) string {
	text := t.Project
	if t.Description != "" {
		text += ": " + t.Description
	}
	if r := []rune(text); len(r) > 48 {
		text = string(r[:47]) + "…"
	}
	return strings.ReplaceAll(text, "&", "&&")
}

// StatusText says in one line what the recorder does.
func StatusText(s state.Status) string {
	switch s.Mode {
	case state.Paused:
		return "Pausiert"
	case state.Idle:
		return "Wartet, niemand am Rechner"
	case state.OffHours:
		return "Wartet, außerhalb des Zeitplans"
	case state.Failed:
		return "Fehler: " + s.Error
	}
	if s.Session == 1 {
		return "Nimmt auf, 1 Bild seit dem Start"
	}
	return fmt.Sprintf("Nimmt auf, %d Bilder seit dem Start", s.Session)
}

// Autostart implements api.Host.
func (a *App) Autostart() (bool, error) { return a.app.Autostart.IsEnabled() }

// SetAutostart implements api.Host.
func (a *App) SetAutostart(on bool) error {
	if !on {
		return a.app.Autostart.Disable()
	}
	return a.app.Autostart.EnableWithOptions(application.AutostartOptions{
		Identifier: autostartID, Arguments: []string{AutostartFlag},
	})
}

// PickFolder implements api.Host.
func (a *App) PickFolder(start string) (string, error) {
	return a.app.Dialog.OpenFile().CanChooseFiles(false).CanChooseDirectories(true).CanCreateDirectories(true).
		SetTitle("Ordner für die Aufnahmen").SetDirectory(start).PromptForSingleSelection()
}

// OpenURL implements api.Host.
func (a *App) OpenURL(url string) error { return a.app.Browser.OpenURL(url) }

// OpenFolder implements api.Host.
func (a *App) OpenFolder(path string) error {
	cmd := exec.Command("explorer.exe", path)
	if err := cmd.Start(); err != nil {
		return err
	}
	// explorer.exe returns 1 even when it works.
	go func() { _ = cmd.Wait() }()
	return nil
}
