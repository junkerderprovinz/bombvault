package desktop

import (
	"cmp"
	"context"
	"fmt"
	"io"

	"github.com/junkerderprovinz/bombvault/internal/imager"
)

const imagerUsage = `  install-imager  allow whole-disk backups: set up the helper that reads
                  disks as root, after asking for the administrator password
  uninstall-imager
                  undo install-imager
`

func installImager(packed Tools, out io.Writer) int {
	from := imager.From{
		Imager: cmp.Or(packed.Imager, bundled("bombvault-imager")),
		Restic: cmp.Or(packed.Restic, bundled("restic")),
		Rclone: cmp.Or(packed.Rclone, bundled("rclone")),
	}
	if err := imager.Install(context.Background(), from); err != nil {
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
