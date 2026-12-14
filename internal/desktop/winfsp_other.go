//go:build !windows

package desktop

import (
	"fmt"
	"io"
)

const winfspUsage = ""

func installWinFsp(_, stderr io.Writer) int {
	_, _ = fmt.Fprintln(stderr, "install-winfsp is only for Windows")
	return 2
}
