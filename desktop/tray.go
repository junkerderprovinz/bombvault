package main

import (
	"log"
	"sync/atomic"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/desktop"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// The main window opens at the width the app's sidebar layout starts at.
const (
	mainWidth     = 1280
	mainHeight    = 860
	mainMinWidth  = 360
	mainMinHeight = 480
)

// tipPoll is how often the tray icon's tooltip asks whether a backup runs.
const tipPoll = 5 * time.Second

type tray struct {
	words    words
	instance *desktop.Instance
	inTray   bool
	place    *placeFile

	app  *application.App
	icon *application.SystemTray
	main *application.WebviewWindow

	opening     placement
	broughtBack atomic.Bool
}

func (t *tray) attach(app *application.App) {
	t.app = app
	ground := application.NewRGB(244, 244, 244)
	if darkMode() {
		ground = application.NewRGB(22, 22, 22)
	}
	window := mainWindow(settleTitleBars())
	window.Hidden = showOnLoad || t.inTray
	window.BackgroundColour = ground
	t.opening = t.place.opening()
	t.opening.apply(&window)
	t.main = app.Window.NewWithOptions(window)
	hideOnClose(app, t.main)
	t.followWindow()
	if !window.Hidden {
		t.placeWhenRunning()
	}
	if showOnLoad && !t.inTray {
		whenLoaded(t.main, t.showMain)
	}

	t.icon = app.SystemTray.New()
	// On Linux the label is the item's id and title in the panel.
	t.icon.SetLabel("BombVault")
	t.icon.SetIcon(trayIcon)
	t.icon.SetTooltip(t.words.tipIdle)
	menu := application.NewMenu()
	menu.Add(t.words.open).OnClick(func(*application.Context) { t.showMain() })
	menu.AddSeparator()
	menu.Add(t.words.backUpNow).OnClick(func(*application.Context) { t.backUpNow() })
	menu.AddSeparator()
	menu.Add(t.words.quit).OnClick(func(*application.Context) { t.app.Quit() })
	t.icon.SetMenu(menu)
	t.icon.OnClick(t.showMain)
	go t.followBackups()
}

// mainWindow is the app's main window. The page draws its title bar in the
// app's style, unless the window manager puts one on it regardless.
func mainWindow(systemBar bool) application.WebviewWindowOptions {
	page := "/"
	if systemBar {
		page = framedPage
	}
	return application.WebviewWindowOptions{
		Name:      "main",
		Title:     "BombVault",
		Width:     mainWidth,
		Height:    mainHeight,
		MinWidth:  mainMinWidth,
		MinHeight: mainMinHeight,
		URL:       page,
		Frameless: !systemBar,
		Windows:   application.WindowsWindow{Theme: application.SystemDefault},
	}
}

// showMain brings the app's main window to the front.
func (t *tray) showMain() {
	t.bringBack()
	if t.main.IsMinimised() {
		t.main.UnMinimise()
	}
	t.main.Show().Focus()
}

func (t *tray) backUpNow() {
	started, err := t.instance.BackUpNow()
	if err != nil {
		log.Printf("tray: back up now: %v", err)
		return
	}
	if started {
		t.icon.SetTooltip(t.words.tipRunning)
	}
}

// followBackups keeps the tooltip saying whether a backup runs, also one the
// schedule started.
func (t *tray) followBackups() {
	running := false
	for {
		select {
		case <-t.app.Context().Done():
			return
		case <-time.After(tipPoll):
		}
		now := t.instance.BackingUp()
		if now == running {
			continue
		}
		running = now
		tip := t.words.tipIdle
		if now {
			tip = t.words.tipRunning
		}
		application.InvokeAsync(func() { t.icon.SetTooltip(tip) })
	}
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
