package main

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/junkerderprovinz/bombvault/internal/desktop"
	"github.com/junkerderprovinz/bombvault/internal/rescue"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// rescueFlag starts the app as the screens of the rescue stick, which cage
// shows full screen. With lanFlag besides it serves them on the network for
// a computer whose graphics do not come up. With screenFlag it starts cage
// with the stick's keyboard layout, and cage starts the screens.
const (
	rescueFlag = "--rescue"
	lanFlag    = "--lan"
	screenFlag = "--screen"
)

// lanPort is where a browser on another device finds the rescue screens.
const lanPort = 443

// rescueBin holds restic and rclone. The initramfs mounts /run noexec, and
// the stick's root lives in memory as well.
const rescueBin = "/var/lib/bombvault/bin"

// runScreen runs cage with the stick's keyboard layout around the rescue
// screens and returns cage's exit code.
func runScreen() int {
	layout := rescue.Keyboard("/")
	log.Printf("rescue: keyboard %s", layout)
	self, err := os.Executable()
	if err != nil {
		log.Print(err)
		return 1
	}
	cmd := exec.Command("cage", "-s", "--", self, rescueFlag) //nolint:gosec // G204: this program inside cage
	cmd.Env = append(os.Environ(), "XKB_DEFAULT_LAYOUT="+layout)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		if exit, ok := errors.AsType[*exec.ExitError](err); ok {
			return exit.ExitCode()
		}
		log.Print(err)
		return 1
	}
	return 0
}

func runRescue(onLAN bool) {
	packed, err := fs.Sub(bundledTools, "build/tools")
	if err != nil {
		log.Fatal(err)
	}
	tools, err := desktop.UnpackTools(packed, rescueBin)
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
		Icon:       windowIcon(),
		Assets:     application.AssetOptions{Handler: oneShotEvents(r.Handler(nil, "")), DisableLogging: true},
		Linux:      application.LinuxOptions{ProgramName: "BombVault"},
		OnShutdown: r.Close,
	})
	settleTitleBars()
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
