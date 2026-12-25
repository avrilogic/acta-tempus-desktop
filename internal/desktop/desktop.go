// Package desktop is the program on the desktop: the Wails window with the web
// UI, the icon in the notification area, the hotkey and the autostart.
package desktop

import (
	"fmt"
	"log/slog"
	"net/http"
	"os/exec"
	"path/filepath"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"

	"screen-dvr/assets"
	"screen-dvr/internal/api"
	"screen-dvr/internal/eventlog"
	"screen-dvr/internal/export"
	"screen-dvr/internal/state"
	"screen-dvr/internal/version"
	"screen-dvr/internal/webui"
)

const (
	windowName  = "main"
	autostartID = "ActaTempusDVR"
	hotkey      = "Ctrl+Shift+R"

	// AutostartFlag tells the program that Windows started it: it stays in
	// the notification area.
	AutostartFlag = "--autostart"
)

// App is the running program.
type App struct {
	app  *application.App
	tray *application.SystemTray

	menu   *application.Menu
	status *application.MenuItem
	pause  *application.MenuItem

	mu   sync.Mutex // guards opening the window
	mode state.Mode
}

// New prepares the program. When it runs already, New shows the window of the
// other instance and ends the process.
func New(keys api.KeyStore, onShutdown func()) *App {
	a := &App{}
	mux := http.NewServeMux()
	mux.Handle("/api/", api.New(version.Version, state.ConfigFile, keys, a).Handler())
	mux.Handle("/", webui.Handler())

	a.app = application.New(application.Options{
		Name:        version.Name,
		Description: "Bildschirm-Rekorder und Zeiterfassung für ActaTempus",
		LogLevel:    slog.LevelWarn,
		Assets:      application.AssetOptions{Handler: mux, DisableLogging: true},
		OnShutdown:  onShutdown,
		ErrorHandler: func(err error) {
			eventlog.Add("Oberfläche: %v", err)
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID:               "com.jeanavril.actatempusdvr",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) { a.Open("") },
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
	if err := a.app.GlobalShortcut.Register(hotkey, state.TogglePause); err != nil {
		eventlog.Add("Tastenkürzel %s: %v", hotkey, err)
	}
	state.OnChange(a.show)
	return a
}

func webviewData() string {
	dir, err := filepath.Abs("webview")
	if err != nil {
		return ""
	}
	return dir
}

// Run shows the window, unless quiet, and blocks until the program ends.
func (a *App) Run(quiet bool) error {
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
		BackgroundColour: application.NewRGB(0xf7, 0xf9, 0xfc),
		Windows:          application.WindowsWindow{Theme: application.Light},
	})
}

func (a *App) buildTray() {
	a.menu = a.app.NewMenu()
	a.status = a.menu.Add("Startet …").SetEnabled(false)
	a.menu.AddSeparator()
	for _, item := range [][2]string{
		{"Mein Tag", "/"}, {"Galerie", "/gallery"}, {"Statistik", "/stats"}, {"Einstellungen", "/settings"},
	} {
		a.menu.Add(item[0]).OnClick(func(*application.Context) { a.Open(item[1]) })
	}
	a.menu.AddSeparator()
	a.pause = a.menu.Add("Pausieren").OnClick(func(*application.Context) { state.TogglePause() })
	a.menu.Add("Als ZIP exportieren").OnClick(func(*application.Context) { export.ZIPAll(state.Config().OutputDir) })
	a.menu.AddSeparator()
	a.menu.Add("Beenden").OnClick(func(*application.Context) { a.app.Quit() })

	a.tray = a.app.SystemTray.New()
	a.tray.SetIcon(assets.TrayRecording)
	a.tray.SetTooltip(version.Name)
	a.tray.SetMenu(a.menu)
	a.tray.OnClick(func() { a.Open("") })
}

// show puts the status into the tray and tells the window.
func (a *App) show(s state.Status) {
	text := StatusText(s)
	a.tray.SetTooltip(version.Name + " – " + text)
	a.status.SetLabel(text)
	if s.Mode != a.mode {
		a.mode = s.Mode
		icon, label := assets.TrayRecording, "Pausieren"
		if s.Mode != state.Recording {
			icon = assets.TrayPaused
		}
		if state.IsPaused() {
			label = "Fortsetzen"
		}
		a.tray.SetIcon(icon)
		a.pause.SetLabel(label)
	}
	a.menu.Update()
	a.app.Event.Emit("status", s)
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
