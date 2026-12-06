package hostfs

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// Native returns the operating system's form of the virtual path p, so
// /C/Users/x becomes C:\Users\x. A path that does not start with a drive is
// returned as it is.
func Native(p string) string {
	if !strings.HasPrefix(p, "/") {
		return p
	}
	drive, rest, _ := strings.Cut(p[1:], "/")
	if len(drive) != 1 || !isLetter(drive[0]) {
		return p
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

// readRoot lists the drives that hold files. An optical drive is left out,
// since an empty one fails every read, and so is a letter Windows cannot name
// a root for.
func readRoot() ([]fs.DirEntry, error) {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil, err
	}
	var drives []fs.DirEntry
	for i := range 26 {
		if mask&(1<<i) == 0 {
			continue
		}
		letter := string(rune('A' + i))
		root, err := windows.UTF16PtrFromString(letter + `:\`)
		if err != nil {
			return nil, err
		}
		switch windows.GetDriveType(root) {
		case windows.DRIVE_UNKNOWN, windows.DRIVE_NO_ROOT_DIR, windows.DRIVE_CDROM:
			continue
		}
		drives = append(drives, drive(letter))
	}
	return drives, nil
}

// drive is a drive listed as a directory of the virtual root.
type drive string

func (d drive) Name() string               { return string(d) }
func (d drive) IsDir() bool                { return true }
func (d drive) Type() fs.FileMode          { return fs.ModeDir }
func (d drive) Info() (fs.FileInfo, error) { return os.Stat(string(d) + `:\`) }
