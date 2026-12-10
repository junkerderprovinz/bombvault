package paths

import (
	"io/fs"
	"syscall"
)

// linkToRefuse reports whether fi is a symbolic link or a junction. Any user
// who may change a folder can turn it into a junction without a privilege,
// and it keeps its owner, so no link on Windows is known to be safe.
func linkToRefuse(fi fs.FileInfo) bool {
	if fi.Mode()&fs.ModeSymlink != 0 {
		return true
	}
	// Lstat takes the folder bit off a junction, its file attributes keep it.
	attrs, ok := fi.Sys().(*syscall.Win32FileAttributeData)
	return ok && attrs.FileAttributes&syscall.FILE_ATTRIBUTE_DIRECTORY != 0 && !fi.IsDir()
}
