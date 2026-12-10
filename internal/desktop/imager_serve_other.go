//go:build !windows

package desktop

import (
	"fmt"
	"io"
)

// serveImager is the service side of install-imager, which only Windows has.
func serveImager(_ []string, stderr io.Writer) int {
	_, _ = fmt.Fprint(stderr, usage)
	return 2
}
