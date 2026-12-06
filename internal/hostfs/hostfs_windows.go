package hostfs

import (
	"os"
	"path/filepath"
	"strings"
)

// Native returns the operating system's form of the virtual path p, so
// /C/Users/x becomes C:\Users\x. An absolute path that names no drive, such as
// /, has no single folder on Windows and gives "".
func Native(p string) string {
	if !strings.HasPrefix(p, "/") {
		return filepath.FromSlash(p)
	}
	drive, rest, _ := strings.Cut(p[1:], "/")
	if len(drive) != 1 || !isLetter(drive[0]) {
		return ""
	}
	return strings.ToUpper(drive) + `:\` + filepath.FromSlash(rest)
}

// Virtual returns the virtual form of the native path p, so C:\Users\x becomes
// /C/Users/x. A path no virtual path can name, such as a UNC share or one
// relative to a drive's current folder, gives "".
func Virtual(p string) string {
	vol := filepath.VolumeName(p)
	rest := p[len(vol):]
	if vol == "" {
		if rest != "" && os.IsPathSeparator(rest[0]) {
			return ""
		}
		return filepath.ToSlash(p)
	}
	drive := strings.TrimPrefix(vol, `\\?\`)
	if len(drive) != 2 || drive[1] != ':' || !isLetter(drive[0]) {
		return ""
	}
	if rest == "" {
		rest = `\`
	} else if !os.IsPathSeparator(rest[0]) {
		return ""
	}
	return strings.TrimSuffix("/"+strings.ToUpper(drive[:1])+filepath.ToSlash(filepath.Clean(rest)), "/")
}

func isLetter(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}
