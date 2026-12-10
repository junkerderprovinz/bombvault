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

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/ipc"
	"github.com/junkerderprovinz/bombvault/internal/winsvc"
	"golang.org/x/sys/windows"
)

const imagerUsage = `  install-imager  allow whole-disk backups: set up the service that reads
                  disks with full rights, from an administrator prompt
  uninstall-imager
                  undo install-imager
`

// imagerService reads disks through VSS for the instance, which runs as the
// person signed in and may not.
var imagerService = winsvc.Service{
	Name:        "BombVault Imager",
	Description: "Reads whole disks for BombVault's disk images.",
}

// imagerPipe is where the instance reaches imagerService.
const imagerPipe = `\\.\pipe\bombvault-imager`

func init() {
	diskSource = func() diskimage.Source {
		return diskimage.Remote(func(ctx context.Context) (net.Conn, error) {
			return ipc.Dial(ctx, ipc.At(imagerPipe))
		})
	}
}

func installImager(_ Tools, out io.Writer) int {
	exe, err := installedExe()
	if err == nil {
		var sid string
		if sid, err = currentUserSID(); err == nil {
			err = imagerService.Install(exe, "serve-imager", "--owner", sid)
		}
	}
	if err == nil {
		err = imagerService.Start()
	}
	if err != nil {
		_, _ = fmt.Fprintln(out, err)
		return 1
	}
	_, _ = fmt.Fprintln(out, "whole-disk backups are allowed now")
	return 0
}

func uninstallImager(out io.Writer) int {
	if err := imagerService.Uninstall(); err != nil {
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
		return "", errors.New("the disk reader runs with full rights, so it can only be set up from BombVault installed in Program Files")
	}
	return exe, nil
}

func currentUserSID() (string, error) {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", err
	}
	return u.User.Sid.String(), nil
}

// serveImager runs as imagerService and serves the disks to the owner the
// install named, over imagerPipe.
func serveImager(args []string, stderr io.Writer) int {
	fs := flag.NewFlagSet("serve-imager", flag.ContinueOnError)
	fs.SetOutput(stderr)
	owner := fs.String("owner", "", "SID of the user whose instance may read the disks")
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
	err = imagerService.Run(func(ctx context.Context, _ <-chan winsvc.Event) error {
		ln, err := ipc.Listen(ipc.At(imagerPipe), ipc.Owner(*owner))
		if err != nil {
			return err
		}
		return diskimage.Serve(ctx, ln, diskimage.NewSource(dir))
	})
	if err != nil {
		log.Printf("fatal: %v", err)
		return 1
	}
	return 0
}

func openLog(path string) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	return os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600) //nolint:gosec // G304: SYSTEM's own cache folder
}
