package desktop

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/flatpak"
	"github.com/junkerderprovinz/bombvault/internal/imager"
)

const imagerUsage = `  install-imager  allow whole-disk backups: set up the helper that reads
                  disks as root, after asking for the administrator password
  uninstall-imager
                  undo install-imager
`

// helperFrom names the programs a helper setup copies: the ones the app
// unpacked, else the ones beside it.
func helperFrom(packed Tools) imager.From {
	return imager.From{
		Imager: cmp.Or(packed.Imager, bundled("bombvault-imager")),
		Restic: cmp.Or(packed.Restic, bundled("restic")),
		Rclone: cmp.Or(packed.Rclone, bundled("rclone")),
	}
}

func installImager(packed Tools, out io.Writer) int {
	if flatpak.ID() != "" {
		_, _ = fmt.Fprintln(out, "the Flatpak cannot read whole disks, use the AppImage of BombVault for them")
		return 1
	}
	if err := imager.Install(context.Background(), helperFrom(packed)); err != nil {
		_, _ = fmt.Fprintln(out, err)
		return 1
	}
	_, _ = fmt.Fprintln(out, "whole-disk backups are allowed now")
	return 0
}

func uninstallImager(out io.Writer) int {
	if err := imager.Uninstall(context.Background()); err != nil {
		_, _ = fmt.Fprintln(out, err)
		return 1
	}
	return 0
}

// wireDisks lets the service read whole disks through the helper and offer
// to set it up.
func wireDisks(svc *api.Service, packed Tools) {
	svc.SetDiskSource(imager.Source{Version: api.Version})
	svc.SetImagerSetup(imagerSetup{from: helperFrom(packed), install: imager.Install})
}

// imagerSetup sets the helper up from inside the app, through the same
// administrator prompt as install-imager.
type imagerSetup struct {
	from    imager.From
	install func(ctx context.Context, from imager.From) error
}

// ImagerState offers the setup again for a helper of another release, so an
// update of the app reaches the copy that runs as root.
func (s imagerSetup) ImagerState(ctx context.Context) api.ImagerState {
	if !imager.Installed() || errors.Is(imager.Source{Version: api.Version}.Check(ctx), imager.ErrOldHelper) {
		return api.ImagerMissing
	}
	return api.ImagerReady
}

func (s imagerSetup) InstallImager(ctx context.Context) error {
	err := s.install(ctx, s.from)
	if errors.Is(err, imager.ErrRefused) {
		return fmt.Errorf("%w: %w", api.ErrImagerRefused, err)
	}
	return err
}
