// Command desktop-preview is a throwaway preview of BombVault's desktop app on
// Windows: the main window with the app as it runs on one computer, and the
// tray window from web/desk.html. A stand-in for the service answers both
// from memory, and the tray menu switches how the laptop runs and what its
// tray window leads with. Nothing here talks to a server.
package main

import (
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// The app and the tray window as `node build.mjs` builds them from web/.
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
	tray := &tray{stand: stand, words: wordsFor(uiLanguage())}
	app := application.New(application.Options{
		Name:   "BombVault",
		Icon:   appIcon,
		Assets: application.AssetOptions{Handler: assets(pages, stand), DisableLogging: true},
		Windows: application.WindowsOptions{
			DisableQuitOnLastWindowClosed: true,
			// Under the temp folder, so the preview leaves nothing behind
			// that matters.
			WebviewUserDataPath: filepath.Join(os.TempDir(), "bombvault-desktop-preview"),
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID:               "com.junkerderprovinz.bombvault.desktop-preview",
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
