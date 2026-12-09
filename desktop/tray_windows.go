package main

import (
	_ "embed"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

// trayIcon carries a frame for every scale the notification area draws at.
//
//go:embed build/tray.ico
var trayIcon []byte

// showOnLoad has the window wait for its page, so it never shows blank.
const showOnLoad = true

func whenLoaded(w *application.WebviewWindow, show func()) {
	var first sync.Once
	w.OnWindowEvent(events.Windows.WebViewNavigationCompleted, func(*application.WindowEvent) {
		first.Do(func() { application.InvokeAsync(show) })
	})
}

func darkMode() bool { return w32.IsCurrentlyDarkMode() }

// uiLanguage is the first language of the Windows display, such as de-DE.
func uiLanguage() string {
	langs, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err != nil || len(langs) == 0 {
		return "en"
	}
	return langs[0]
}
