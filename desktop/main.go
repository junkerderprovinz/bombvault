// Command desktop is BombVault's desktop app: the instance that backs up this
// computer's folders runs inside it, and its window shows the instance's
// interface without a port anybody else could reach. Started with --tray it
// keeps the window closed until the tray icon opens it. Started with a command
// such as run or status it works as bombvault-desktop does, and with --rescue
// it shows the screens of the rescue stick.
package main

import (
	"cmp"
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"

	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/desktop"
	"github.com/junkerderprovinz/bombvault/internal/flatpak"
	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed build/appicon.png
var appIcon []byte

// windowIcon leaves the icon to the bundle on macOS, where Wails would put a
// fixed picture over the one that follows the system's look.
func windowIcon() []byte {
	if runtime.GOOS == "darwin" {
		return nil
	}
	return appIcon
}

// The restic and rclone programs for this system, gzipped by build.mjs.
//
//go:embed build/tools
var bundledTools embed.FS

func main() {
	// The installer's daily update task starts the program with --update, as
	// SYSTEM. The app does not replace itself, and as SYSTEM it would set up
	// a data folder of its own in the system profile.
	if len(os.Args) == 2 && os.Args[1] == "--update" {
		return
	}
	// The disk reader service runs the program as SYSTEM as well, and the
	// copy Windows starts as administrator to write a rescue stick leaves the
	// tools alone for the same reason.
	if code, ok := desktop.PlatformCommand(os.Args[1:]); ok {
		os.Exit(code)
	}
	if len(os.Args) > 1 && os.Args[1] == rescueFlag {
		if slices.Contains(os.Args[2:], screenFlag) {
			os.Exit(runScreen())
		}
		runRescue(slices.Contains(os.Args[2:], lanFlag))
		return
	}
	paths, err := config.DefaultNativePaths()
	if err != nil {
		log.Fatal(err)
	}
	// Before anything lands in the data folder, the log included.
	if err := desktop.PrepareFolders(paths); err != nil {
		failStart(err)
	}
	packed, err := fs.Sub(bundledTools, "build/tools")
	if err != nil {
		log.Fatal(err)
	}
	tools, err := desktop.UnpackTools(packed, paths.ToolsDir)
	if err != nil {
		failStart(fmt.Errorf("unpacking restic and rclone: %w", err))
	}
	inTray := len(os.Args) == 2 && os.Args[1] == desktop.TrayFlag
	if len(os.Args) > 1 && !inTray {
		os.Exit(desktop.CLI(os.Args[1:], os.Stdout, os.Stderr, tools, true))
	}
	logTo(filepath.Join(paths.DataDir, "logs", "desktop.log"))
	// Wails turns WebKit's DMA-BUF renderer off on NVIDIA itself, but cannot
	// see the driver from inside a Flatpak.
	if flatpak.ID() != "" && os.Getenv("WEBKIT_DISABLE_DMABUF_RENDERER") == "" && flatpak.NVIDIARenders("/sys", os.Getenv) {
		_ = os.Setenv("WEBKIT_DISABLE_DMABUF_RENDERER", "1")
	}
	uniqueID := config.AppID(paths.DataDir)
	in, err := desktop.Open(paths, tools)
	if errors.Is(err, desktop.ErrRunning) {
		showRunning(paths, uniqueID, inTray)
		return
	}
	if err != nil {
		log.Fatalf("starting the instance: %v", err)
	}

	t := &tray{
		words:    wordsFor(uiLanguage()),
		instance: in,
		inTray:   inTray,
		place:    openPlaceFile(filepath.Join(paths.DataDir, "window.json")),
	}
	app := application.New(application.Options{
		Name:   "BombVault",
		Icon:   windowIcon(),
		Assets: application.AssetOptions{Handler: oneShotEvents(in.Pages), DisableLogging: true},
		Windows: application.WindowsOptions{
			DisableQuitOnLastWindowClosed: true,
			WebviewUserDataPath:           filepath.Join(paths.DataDir, "webview"),
		},
		Linux: linuxOptions(),
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID:               uniqueID,
			OnSecondInstanceLaunch: func(application.SecondInstanceData) { t.showMain() },
		},
		OnShutdown: func() {
			in.EndRequests()
			in.Close(true)
		},
	})
	t.attach(app)
	in.SetSaveDialog(func(name string) (string, error) {
		return app.Dialog.SaveFile().SetFilename(name).PromptForSingleSelection()
	})
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

// showRunning hands over to the instance that already uses the data folder.
// Wails brings up the window of a running app and ends this process. An
// instance started with run has no window, so one of this process shows its
// interface, unless the session started the app in the tray.
func showRunning(paths config.NativePaths, uniqueID string, inTray bool) {
	app := application.New(application.Options{
		Name:           "BombVault",
		Icon:           windowIcon(),
		Windows:        application.WindowsOptions{WebviewUserDataPath: filepath.Join(paths.DataDir, "webview")},
		Linux:          application.LinuxOptions{ApplicationID: flatpak.ID(), ProgramName: programName()},
		SingleInstance: &application.SingleInstanceOptions{UniqueID: uniqueID},
	})
	addr := desktop.Address(paths)
	if addr == "" {
		log.Fatalf("starting the instance: %v", desktop.ErrRunning)
	}
	if inTray {
		log.Printf("starting in the tray: the instance at %s backs up this computer already", addr)
		return
	}
	settleTitleBars()
	app.Window.NewWithOptions(runningWindow(addr))
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

// runningWindow shows the instance at addr. Wails takes no calls from a page
// it does not serve itself, so the system's title bar moves and closes it.
func runningWindow(addr string) application.WebviewWindowOptions {
	return application.WebviewWindowOptions{
		Name:   "main",
		Title:  "BombVault",
		Width:  mainWidth,
		Height: mainHeight,
		URL:    addr + framedPage,
	}
}

func linuxOptions() application.LinuxOptions {
	return application.LinuxOptions{
		DisableQuitOnLastWindowClosed: true,
		ApplicationID:                 flatpak.ID(),
		ProgramName:                   programName(),
	}
}

// programName is what GTK names the window class after, and a frameless window
// takes its title from it too. The desktop entry has it as StartupWMClass. The
// desktop finds a Flatpak's launcher by the app's ID alone.
func programName() string {
	return cmp.Or(flatpak.ID(), "BombVault")
}

// logTo writes the log to path as well, since the app has no console to
// show it in.
func logTo(path string) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600) //nolint:gosec // G304: the app's own log
	if err != nil {
		return
	}
	log.SetOutput(io.MultiWriter(os.Stderr, f))
}
