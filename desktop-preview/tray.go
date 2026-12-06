package main

import (
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

// The window is as wide as the page's column with its padding, and tall
// enough that the pairing card and every status page fit without scrolling.
// Only the restore page scrolls.
const (
	windowWidth  = 400
	windowHeight = 700
	trayGap      = 8
)

// A click on the tray icon takes the focus from the window, which hides it,
// before the click itself arrives. A click this soon after is the one that
// hid it, and means close rather than open again.
const refocusGrace = 400 * time.Millisecond

type tray struct {
	stand *standIn
	words words

	app  *application.App
	icon *application.SystemTray
	win  *application.WebviewWindow
	// When a lost focus last hid the window, in Unix nanoseconds.
	hid atomic.Int64
}

func (t *tray) attach(app *application.App) {
	t.app = app
	ground := application.NewRGB(244, 244, 244)
	if w32.IsCurrentlyDarkMode() {
		ground = application.NewRGB(22, 22, 22)
	}
	t.win = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "tray",
		Title:            "BombVault",
		Width:            windowWidth,
		Height:           windowHeight,
		URL:              "/desk.html",
		Frameless:        true,
		AlwaysOnTop:      true,
		Hidden:           true,
		HideOnEscape:     true,
		DisableResize:    true,
		BackgroundColour: ground,
		Windows: application.WindowsWindow{
			HiddenOnTaskbar: true,
			Theme:           application.SystemDefault,
		},
	})
	// Alt+F4 would otherwise destroy the window for good. Quit gets through
	// because the program is ending by then.
	t.win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if app.Context().Err() != nil {
			return
		}
		e.Cancel()
		t.win.Hide()
	})
	t.win.OnWindowEvent(events.Common.WindowLostFocus, func(*application.WindowEvent) {
		if !t.win.IsVisible() {
			return
		}
		t.hid.Store(time.Now().UnixNano())
		t.win.Hide()
	})

	t.icon = app.SystemTray.New()
	t.icon.SetIcon(trayIcon)
	t.icon.SetTooltip("BombVault")
	t.icon.SetMenu(t.menu())
	t.icon.OnClick(t.toggle)
	t.icon.OnDoubleClick(t.open)

	// The window opens once the page has loaded the first time, so starting
	// the preview shows something before anyone finds the icon.
	var first sync.Once
	t.win.OnWindowEvent(events.Windows.WebViewNavigationCompleted, func(*application.WindowEvent) {
		first.Do(func() { application.InvokeAsync(t.open) })
	})
}

func (t *tray) menu() *application.Menu {
	menu := application.NewMenu()
	menu.Add(t.words.open).OnClick(func(*application.Context) { t.open() })
	menu.AddSeparator()

	states := menu.AddSubmenu(t.words.preview)
	for _, name := range situations {
		states.AddRadio(t.words.situations[name], name == t.stand.current()).OnClick(func(*application.Context) {
			t.stand.pick(name)
			t.win.Reload()
			t.open()
		})
	}
	menu.Add(t.words.copyCode).OnClick(func(*application.Context) {
		t.app.Clipboard.SetText(sampleCode)
	})
	menu.AddSeparator()
	menu.Add(t.words.quit).OnClick(func(*application.Context) { t.app.Quit() })
	return menu
}

func (t *tray) toggle() {
	if t.win.IsVisible() {
		t.win.Hide()
		return
	}
	if time.Since(time.Unix(0, t.hid.Load())) < refocusGrace {
		return
	}
	t.open()
}

// open puts the window above the tray icon and gives it the focus.
func (t *tray) open() {
	if err := t.icon.PositionWindow(t.win, trayGap); err != nil {
		log.Printf("place the window at the icon: %v", err)
	}
	clearTaskbar(t.win)
	t.win.Show().Focus()
}

// clearTaskbar moves the window off the taskbar. An auto-hiding taskbar
// leaves the work area the whole screen, so Wails places the window over the
// icon, and the click meant to close it lands on the window instead.
func clearTaskbar(w *application.WebviewWindow) {
	bar := w32.GetTaskbarPosition()
	if bar == nil {
		return
	}
	tb := application.PhysicalToDipRect(application.Rect{
		X: int(bar.Rc.Left), Y: int(bar.Rc.Top),
		Width: int(bar.Rc.Right - bar.Rc.Left), Height: int(bar.Rc.Bottom - bar.Rc.Top),
	})
	b := w.Bounds()
	switch bar.UEdge {
	case w32.ABE_BOTTOM:
		b.Y = min(b.Y, tb.Y-trayGap-b.Height)
	case w32.ABE_TOP:
		b.Y = max(b.Y, tb.Y+tb.Height+trayGap)
	case w32.ABE_LEFT:
		b.X = max(b.X, tb.X+tb.Width+trayGap)
	case w32.ABE_RIGHT:
		b.X = min(b.X, tb.X-trayGap-b.Width)
	}
	w.SetBounds(b)
}

// uiLanguage is the first language of the Windows display, such as de-DE.
func uiLanguage() string {
	langs, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err != nil || len(langs) == 0 {
		return "en"
	}
	return langs[0]
}
