package main

import (
	_ "embed"
	"os/exec"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// trayIcon is a PNG that the menu bar scales to its height.
//
//go:embed build/tray.png
var trayIcon []byte

// showOnLoad is off: the window paints the ground colour until the page is
// in, so it can show at once.
const showOnLoad = false

func whenLoaded(*application.WebviewWindow, func()) {}

// darkMode reports whether the menu bar and windows are dark. The setting is
// missing in light mode, so a failed read means light.
func darkMode() bool {
	out, err := exec.Command("defaults", "read", "-g", "AppleInterfaceStyle").Output()
	return err == nil && strings.TrimSpace(string(out)) == "Dark"
}

// uiLanguage is the first language of the system's list, such as de-DE.
func uiLanguage() string {
	out, err := exec.Command("defaults", "read", "-g", "AppleLanguages").Output()
	if err != nil {
		return "en"
	}
	return firstAppleLanguage(string(out))
}
