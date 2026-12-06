// Package hostfs converts between the paths BombVault works with and those of
// the operating system it runs on. Inside the program an absolute path is a
// POSIX path, and on Windows its first element is the drive, as in /C/Users/x,
// the form restic records the paths of a Windows backup in.
//
// A UNC path such as \\server\share has no virtual form. The service runs as
// SYSTEM, which holds no credentials for a share and sees no mapped drive, and
// restic would record the whole \\server\share as a single folder name. A
// share is a place to back up to, given to restic as a repository.
//
// Native never adds the \\?\ prefix of an extended-length path: the os package
// adds it by itself to a path past the old limit, and so does restic, which is
// a Go program too.
package hostfs

import (
	"io/fs"
	"os"
)

// ReadDir lists the directory at the virtual path p. On Windows the virtual
// root, "/" or "", holds the drives, each a directory named by its letter.
func ReadDir(p string) ([]fs.DirEntry, error) {
	if p == "" || p == "/" {
		return readRoot()
	}
	return os.ReadDir(Native(p))
}
