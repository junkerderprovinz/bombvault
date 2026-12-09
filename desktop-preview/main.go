// Command desktop-preview is a throwaway preview of BombVault's desktop app on
// Windows: the main window with the app as it runs on one computer, opening
// on its first start, and the tray icon with its menu. A stand-in for the
// service answers from memory. Nothing here talks to a server.
package main

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// The app as `node build.mjs` builds it from web/.
//
//go:embed all:build/frontend
var frontend embed.FS

//go:embed build/tray.ico
var trayIcon []byte

//go:embed build/appicon.png
var appIcon []byte

func main() {
	pages, err := fs.Sub(frontend, "build/frontend")
	if err != nil {
		log.Fatal(err)
	}
	stand := newStandIn()
	tray := &tray{words: wordsFor(uiLanguage())}
	// Under the temp folder, so the preview leaves nothing behind that
	// matters.
	dataDir := filepath.Join(os.TempDir(), "bombvault-desktop-preview")
	app := application.New(application.Options{
		Name:   "BombVault",
		Icon:   appIcon,
		Assets: application.AssetOptions{Handler: assets(pages, stand), DisableLogging: true},
		Windows: application.WindowsOptions{
			DisableQuitOnLastWindowClosed: true,
			WebviewUserDataPath:           dataDir,
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID:               appID(dataDir),
			OnSecondInstanceLaunch: func(application.SecondInstanceData) { tray.showMain() },
		},
	})
	tray.attach(app)
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

// assets serves the built pages and hands every /api request to stand.
func assets(pages fs.FS, stand http.Handler) http.Handler {
	files := http.FileServerFS(pages)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			stand.ServeHTTP(w, r)
			return
		}
		// The app's own routes, such as /backups, are pages of index.html.
		if _, err := fs.Stat(pages, strings.TrimPrefix(r.URL.Path, "/")); err != nil {
			r.URL.Path = "/"
		}
		files.ServeHTTP(w, r)
	})
}

// appID names the preview to the system for one data folder, as the app
// does, so a second start on the same folder brings the running window up
// while a test copy with a folder of its own opens a window of its own.
func appID(dataDir string) string {
	dir, err := filepath.Abs(dataDir)
	if err == nil {
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			dir = real
		}
	}
	sum := sha256.Sum256([]byte(strings.ToLower(dir)))
	return "com.junkerderprovinz.bombvault.desktop-preview.d" + hex.EncodeToString(sum[:6])
}
