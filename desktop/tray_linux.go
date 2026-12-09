package main

import (
	_ "embed"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// trayIcon is a PNG, the one format Wails hands a StatusNotifierItem host.
//
//go:embed build/tray.png
var trayIcon []byte

// showOnLoad is off: WebKitGTK paints the window's ground until the page is
// in, so the window can show at once.
const showOnLoad = false

func whenLoaded(*application.WebviewWindow, func()) {}

// darkMode is left to the page, which follows the desktop's colour scheme
// once it has loaded.
func darkMode() bool { return false }

// uiLanguage is the language of the session, such as de_DE.UTF-8.
func uiLanguage() string {
	for _, v := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if l := os.Getenv(v); l != "" {
			return l
		}
	}
	return "en"
}
