// Command desktop-preview is a throwaway preview of BombVault's tray app on
// Windows. It shows the tray window from web/desk.html with a stand-in for
// the node service that answers from memory, and a tray submenu that switches
// between the situations the window can show. Nothing here talks to a home or
// keeps anything between starts.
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

// The tray window as `node build.mjs` builds it from web/desk.html.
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
	files := http.FileServerFS(pages)
	assets := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			stand.ServeHTTP(w, r)
			return
		}
		files.ServeHTTP(w, r)
	})

	tray := &tray{stand: stand, words: wordsFor(uiLanguage())}
	app := application.New(application.Options{
		Name:   "BombVault",
		Icon:   appIcon,
		Assets: application.AssetOptions{Handler: assets, DisableLogging: true},
		Windows: application.WindowsOptions{
			DisableQuitOnLastWindowClosed: true,
			// Under the temp folder, so the preview leaves nothing behind
			// that matters.
			WebviewUserDataPath: filepath.Join(os.TempDir(), "bombvault-desktop-preview"),
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID:               "com.junkerderprovinz.bombvault.desktop-preview",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) { tray.open() },
		},
	})
	tray.attach(app)
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
