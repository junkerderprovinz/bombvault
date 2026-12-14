package desktop

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/elevate"
	"github.com/junkerderprovinz/bombvault/internal/ipc"
	"github.com/junkerderprovinz/bombvault/internal/winsvc"
	"golang.org/x/sys/windows"
)

const imagerUsage = `  install-imager  allow whole-disk backups: set up the service that reads
                  disks with full rights, from an administrator prompt
  uninstall-imager
                  undo install-imager
`

// imagerPipe is where the instance reaches winsvc.Imager.
const imagerPipe = `\\.\pipe\bombvault-imager`

// wireDisks lets the service read whole disks through winsvc.Imager and
// offer to set it up.
func wireDisks(svc *api.Service, _ Tools) {
	svc.SetDiskSource(diskimage.Remote(func(ctx context.Context) (net.Conn, error) {
		return ipc.Dial(ctx, ipc.At(imagerPipe))
	}))
	svc.SetImagerSetup(imagerService{})
}

// imagerService sets up winsvc.Imager from the instance, through the UAC
// prompt.
type imagerService struct{}

func (imagerService) ImagerState(context.Context) api.ImagerState {
	if running, err := winsvc.Imager.Running(); err == nil && running {
		return api.ImagerReady
	}
	if !elevate.IsAdmin() {
		return api.ImagerAdminsOnly
	}
	return api.ImagerMissing
}

// InstallImager runs install-imager of the installed program as an
// administrator. A portable copy is refused before the prompt, as the
// service would run it with full rights.
func (imagerService) InstallImager(ctx context.Context) error {
	exe, err := installedExe()
	if err != nil {
		return err
	}
	if err := elevate.Run(ctx, exe, "install-imager"); err != nil {
		if errors.Is(err, elevate.ErrRefused) {
			return api.ErrImagerRefused
		}
		return err
	}
	return nil
}

func installImager(_ Tools, out io.Writer) int {
	exe, err := installedExe()
	if err == nil {
		err = winsvc.Imager.Install(exe, "serve-imager")
	}
	if err == nil {
		err = winsvc.Imager.Start()
	}
	if err != nil {
		_, _ = fmt.Fprintln(out, err)
		return 1
	}
	_, _ = fmt.Fprintln(out, "whole-disk backups are allowed now")
	return 0
}

func uninstallImager(out io.Writer) int {
	if err := winsvc.Imager.Uninstall(); err != nil {
		_, _ = fmt.Fprintln(out, err)
		return 1
	}
	return 0
}

// installedExe is this program if it lies under Program Files. The service
// runs it as SYSTEM, so a copy anyone could replace must not become it.
func installedExe() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	root, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		return "", err
	}
	if rel, err := filepath.Rel(root, exe); err != nil || strings.HasPrefix(rel, "..") {
		return "", errors.New("a service of BombVault runs with full rights, so it can only be set up from BombVault installed in Program Files")
	}
	return exe, nil
}

// serveImager runs as winsvc.Imager and serves the disks over imagerPipe to
// the members of the Administrators, elevated or not.
func serveImager(args []string, stderr io.Writer) int {
	fs := flag.NewFlagSet("serve-imager", flag.ContinueOnError)
	fs.SetOutput(stderr)
	if fs.Parse(args) != nil {
		return 2
	}
	// The cache folder of SYSTEM, which no one else can write to: the shadow
	// set marker in it decides which shadow copies a later start deletes.
	cache, err := os.UserCacheDir()
	if err != nil {
		log.Printf("fatal: %v", err)
		return 1
	}
	dir := filepath.Join(cache, "BombVault Imager")
	if f, err := openLog(filepath.Join(dir, "imager.log")); err == nil {
		log.SetOutput(f)
		defer f.Close() //nolint:errcheck // a log file
	}
	err = winsvc.Imager.Run(func(ctx context.Context, _ <-chan winsvc.Event) error {
		ln, err := ipc.Listen(ipc.At(imagerPipe), ipc.Admins())
		if err != nil {
			return err
		}
		return diskimage.Serve(ctx, ln, diskimage.NewSource(dir), admitAdmins)
	})
	if err != nil {
		log.Printf("fatal: %v", err)
		return 1
	}
	return 0
}

func admitAdmins(c net.Conn) error {
	err := ipc.ClientIsAdmin(c)
	if err != nil {
		log.Printf("refused a client: %v", err)
	}
	return err
}

func openLog(path string) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	return os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600) //nolint:gosec // G304: SYSTEM's own cache folder
}
