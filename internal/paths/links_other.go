//go:build !windows

package paths

import (
	"io/fs"
	"os"
	"syscall"
)

// processUID is the user this program runs as.
var processUID = os.Getuid()

// linkToRefuse reports whether fi is a link that neither root nor the user
// this program runs as made. A link belongs to whoever made it, so one from
// root, such as /home on some systems, or from that user is no attack.
func linkToRefuse(fi fs.FileInfo) bool {
	if fi.Mode()&fs.ModeSymlink == 0 {
		return false
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	return !ok || (st.Uid != 0 && int64(st.Uid) != int64(processUID))
}
