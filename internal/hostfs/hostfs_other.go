//go:build !windows

package hostfs

import (
	"io/fs"
	"os"
)

// Native returns the operating system's form of the virtual path p, which
// outside Windows is p itself.
func Native(p string) string { return p }

// Virtual returns the virtual form of the native path p, which outside Windows
// is p itself.
func Virtual(p string) string { return p }

func readRoot() ([]fs.DirEntry, error) { return os.ReadDir("/") }
