package backup

import (
	"fmt"
	"testing"
)

type folderReason struct{ msg string }

func (e folderReason) Error() string     { return e.msg }
func (e folderReason) RunReason() string { return e.msg }

// A failure whose folder is the one place to look keeps it in the run record.
func TestARunReasonThatNamesItsFolderKeepsIt(t *testing.T) {
	const msg = "the storage location disappeared: /mnt/usb/repo"
	if got := truncateErr(fmt.Errorf("files backup: %w", folderReason{msg})); got != "files backup: "+msg {
		t.Errorf("truncateErr = %q", got)
	}
	if got := truncateErr(fmt.Errorf("other: /mnt/usb/repo")); got == "other: /mnt/usb/repo" {
		t.Error("any other path still has to be scrubbed")
	}
}
