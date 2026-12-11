//go:build !linux

package desktop

import (
	"fmt"
	"io"

	"github.com/junkerderprovinz/bombvault/internal/api"
)

const imagerUsage = ""

// installImager has nothing to set up off Linux, where the service reads
// disks itself.
func installImager(_ Tools, out io.Writer) int {
	_, _ = fmt.Fprintln(out, "whole-disk backups need no helper on this system")
	return 0
}

func uninstallImager(io.Writer) int { return 0 }

func wireDisks(*api.Service, Tools) {}
