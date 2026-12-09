package restic

import (
	"strings"

	"golang.org/x/sys/windows"
)

// heldOpen reports whether restic could not read a file because another
// program held it open. restic words the error in the language of Windows,
// as this process does, so the system's own text is what to look for.
func heldOpen(msg string) bool {
	for _, errno := range []windows.Errno{windows.ERROR_SHARING_VIOLATION, windows.ERROR_LOCK_VIOLATION} {
		if strings.HasSuffix(msg, ": "+errno.Error()) {
			return true
		}
	}
	return false
}
