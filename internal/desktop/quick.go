package desktop

import (
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

const (
	quickName      = "quick"
	quickWidth     = 360
	quickHeight    = 420 // until the page says how much it needs
	quickMinHeight = 160
	quickMaxHeight = 720
	quickGap       = 12
	// How long the hidden window stays ready. After that it goes away, so a day
	// of recording does not keep a browser in memory.
	quickRests = 10 * time.Minute
	// A click on the icon takes the focus away first, which hides the window.
	// It must not come back with the same click.
	quickSameClick = 300 * time.Millisecond
	// The window appears when its page is there, or then at the latest.
	quickAppears = 1500 * time.Millisecond
)

// toggleQuick shows or hides the small window with the clock at the icon.
func (a *App) toggleQuick() {
	a.mu.Lock()
	defer a.mu.Unlock()
	w, ok := a.app.Window.GetByName(quickName)
	switch {
	case !ok:
		a.makeQuick()
	case w.IsVisible():
		w.Hide()
	case time.Since(a.quickHidden) > quickSameClick:
		a.showQuick(w)
	}
}

// makeQuick opens the window hidden. It shows itself with the first
// fitQuick. It runs under the lock.
func (a *App) makeQuick() {
	w := a.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             quickName,
		Title:            "Uhr",
		URL:              "/quick",
		Width:            quickWidth,
		Height:           quickHeight,
		Hidden:           true,
		Frameless:        true,
		DisableResize:    true,
		AlwaysOnTop:      true,
		HideOnEscape:     true,
		BackgroundColour: background,
		Windows:          application.WindowsWindow{Theme: application.Light, HiddenOnTaskbar: true},
	})
	a.quickFresh = true
	// Not Common.WindowLostFocus: that also comes when the page itself takes
	// the focus from its frame.
	w.OnWindowEvent(events.Windows.WindowInactive, func(*application.WindowEvent) {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.quickHidden = time.Now()
		w.Hide()
		a.restQuick()
	})
	time.AfterFunc(quickAppears, func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.firstQuick(w)
	})
}

// firstQuick shows a window that was just made. It runs under the lock.
func (a *App) firstQuick(w application.Window) {
	if a.quickFresh {
		a.quickFresh = false
		a.showQuick(w)
	}
}

// fitQuick gives the window the height of its page. The first call shows it.
func (a *App) fitQuick(height int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	w, ok := a.app.Window.GetByName(quickName)
	if !ok || (!a.quickFresh && !w.IsVisible()) {
		return
	}
	w.SetSize(quickWidth, min(max(height, quickMinHeight), quickMaxHeight))
	_ = a.tray.PositionWindow(w, quickGap)
	a.firstQuick(w)
}

// showQuick runs under the lock.
func (a *App) showQuick(w application.Window) {
	if a.quickRest != nil {
		a.quickRest.Stop()
	}
	_ = a.tray.PositionWindow(w, quickGap)
	w.Show()
	w.Focus()
}

// restQuick closes the window for good unless it is needed again soon. It runs
// under the lock.
func (a *App) restQuick() {
	if a.quickRest != nil {
		a.quickRest.Stop()
	}
	a.quickRest = time.AfterFunc(quickRests, func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		if w, ok := a.app.Window.GetByName(quickName); ok && !w.IsVisible() {
			w.Close()
		}
	})
}
