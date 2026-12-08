package api

import (
	"path"
	"regexp"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/restic"
)

// driveFolderRe is a folder on a drive in the form the page sends, C/Users/x.
var driveFolderRe = regexp.MustCompile(`^[A-Za-z](/[^\\:]*)?$`)

// localFormRefusal refuses a local location below the filesystem root, whose
// folders are the drives, that is not a folder on a drive. Windows reads a
// backslash path against the current drive, and restic waits many minutes on
// a network path it cannot open. A leading slash is left to the rule for
// absolute paths.
func localFormRefusal(mountRoot, loc string) error {
	switch {
	case path.Clean(mountRoot) != "/", restic.IsRemoteRepo(loc):
		return nil
	case strings.HasPrefix(loc, `\\`), strings.HasPrefix(loc, "//"):
		return errLocationNetworkShare
	case strings.HasPrefix(loc, "/"), driveFolderRe.MatchString(loc):
		return nil
	}
	return errLocationNotOnDrive
}

// driveColonRe is a drive written the Windows way at the start of a path.
var driveColonRe = regexp.MustCompile(`^([A-Za-z]):(/|$)`)

// driveForm writes a path that starts with a drive like C:/Users/x in the form
// a location on this computer takes, C/Users/x.
func driveForm(loc string) string {
	return driveColonRe.ReplaceAllString(loc, "$1$2")
}
