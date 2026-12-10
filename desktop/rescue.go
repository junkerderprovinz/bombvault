package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/junkerderprovinz/bombvault/internal/desktop"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// rescueFlag starts the app as the screens of the rescue stick, which cage
// shows full screen. With lanFlag besides it serves them on the network for
// a computer whose graphics do not come up.
const (
	rescueFlag = "--rescue"
	lanFlag    = "--lan"
)

// lanPort is where a browser on another device finds the rescue screens.
const lanPort = 443

// rescueBin holds restic and rclone. The initramfs mounts /run noexec, and
// the stick's root lives in memory as well.
const rescueBin = "/var/lib/bombvault/bin"

func runRescue(onLAN bool) {
	tools, err := unpackTools(bundledTools, rescueBin)
	if err != nil {
		log.Fatalf("unpacking restic and rclone: %v", err)
	}
	logTo(filepath.Join(desktop.RescueDir, "logs", "rescue.log"))
	r, err := desktop.OpenRescue(desktop.RescueDir, tools)
	if err != nil {
		log.Fatalf("starting the rescue: %v", err)
	}
	if onLAN {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		err := desktop.ServeRescueLAN(ctx, r, lanPort, os.Stdout)
		r.Close()
		if err != nil {
			log.Fatal(err)
		}
		return
	}
	app := application.New(application.Options{
		Name:       "BombVault Rescue",
		Icon:       appIcon,
		Assets:     application.AssetOptions{Handler: oneShotEvents(r.Handler(nil, "")), DisableLogging: true},
		Linux:      application.LinuxOptions{ProgramName: "BombVault"},
		OnShutdown: r.Close,
	})
	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "rescue",
		Title:            "BombVault Rescue",
		URL:              "/rescue",
		Frameless:        true,
		StartState:       application.WindowStateFullscreen,
		BackgroundColour: application.NewRGB(22, 22, 22),
	})
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
