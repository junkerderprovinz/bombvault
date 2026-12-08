package main

import (
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

// The main window opens at the width the app's sidebar layout starts at.
const (
	mainWidth  = 1280
	mainHeight = 860
)

// How long the tooltip says a backup runs after Back up now, as the stand-in
// runs none.
const runShown = 20 * time.Second

type tray struct {
	words words

	app    *application.App
	icon   *application.SystemTray
	main   *application.WebviewWindow
	backUp *application.MenuItem
	menu   *application.Menu

	mu      sync.Mutex
	running *time.Timer
}

func (t *tray) attach(app *application.App) {
	t.app = app
	ground := application.NewRGB(244, 244, 244)
	if w32.IsCurrentlyDarkMode() {
		ground = application.NewRGB(22, 22, 22)
	}
	t.main = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "main",
		Title:            "BombVault",
		Width:            mainWidth,
		Height:           mainHeight,
		MinWidth:         360,
		MinHeight:        480,
		URL:              "/",
		Hidden:           true,
		BackgroundColour: ground,
		// The page draws its own title bar in the app's style.
		Frameless: true,
		Windows:   application.WindowsWindow{Theme: application.SystemDefault},
	})
	hideOnClose(app, t.main)

	t.icon = app.SystemTray.New()
	t.icon.SetIcon(trayIcon)
	t.icon.SetTooltip(t.words.tipIdle)
	t.menu = application.NewMenu()
	t.menu.Add(t.words.open).OnClick(func(*application.Context) { t.showMain() })
	t.menu.AddSeparator()
	t.backUp = t.menu.Add(t.words.backUpNow).OnClick(func(*application.Context) { t.backUpNow() })
	t.menu.AddCheckbox(t.words.pause, false).OnClick(func(ctx *application.Context) {
		t.setPaused(ctx.IsChecked())
	})
	t.menu.AddSeparator()
	t.menu.Add(t.words.quit).OnClick(func(*application.Context) { t.app.Quit() })
	t.icon.SetMenu(t.menu)
	t.icon.OnClick(t.showMain)

	// Starting the program opens the app like any installed program, on its
	// first start with the setup. The window waits for its page, so it never
	// shows blank.
	var first sync.Once
	t.main.OnWindowEvent(events.Windows.WebViewNavigationCompleted, func(*application.WindowEvent) {
		first.Do(func() { application.InvokeAsync(t.showMain) })
	})
}

// showMain brings the app's main window to the front.
func (t *tray) showMain() {
	if t.main.IsMinimised() {
		t.main.UnMinimise()
	}
	t.main.Show().Focus()
}

func (t *tray) backUpNow() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.running != nil {
		t.running.Stop()
	}
	t.icon.SetTooltip(t.words.tipRunning)
	t.running = time.AfterFunc(runShown, func() {
		application.InvokeAsync(func() { t.icon.SetTooltip(t.words.tipIdle) })
	})
}

// setPaused holds back every backup until the pause is taken off again, so
// Back up now waits too.
func (t *tray) setPaused(paused bool) {
	t.mu.Lock()
	if t.running != nil {
		t.running.Stop()
		t.running = nil
	}
	t.mu.Unlock()
	t.backUp.SetEnabled(!paused)
	if paused {
		t.icon.SetTooltip(t.words.tipPaused)
	} else {
		t.icon.SetTooltip(t.words.tipIdle)
	}
	t.menu.Update()
}

// hideOnClose keeps the window for the next open, and backups keep running
// in the tray: Alt+F4 or the close button would otherwise destroy it for
// good. Quit gets through because the program is ending by then.
func hideOnClose(app *application.App, w *application.WebviewWindow) {
	w.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if app.Context().Err() != nil {
			return
		}
		e.Cancel()
		w.Hide()
	})
}

// uiLanguage is the first language of the Windows display, such as de-DE.
func uiLanguage() string {
	langs, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err != nil || len(langs) == 0 {
		return "en"
	}
	return langs[0]
}
