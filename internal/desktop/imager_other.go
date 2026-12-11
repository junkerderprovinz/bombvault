//go:build !linux && !windows

package desktop

import (
	"fmt"
	"io"

	"github.com/junkerderprovinz/bombvault/internal/api"
)

const imagerUsage = ""

// installImager has nothing to set up on a system without a disk helper.
func installImager(_ Tools, out io.Writer) int {
	_, _ = fmt.Fprintln(out, "whole-disk backups need no helper on this system")
	return 0
}

func uninstallImager(io.Writer) int { return 0 }

func wireDisks(*api.Service, Tools) {}
