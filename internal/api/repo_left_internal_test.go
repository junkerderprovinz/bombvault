package api

import (
	"fmt"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/restic"
)

func TestTheFolderABackupMayHaveLeftDataInReachesTheRunRecord(t *testing.T) {
	err := fmt.Errorf("%w: /mnt/usb/repo", restic.ErrRepoLeft)
	if got, want := truncateRunErr(err), restic.ReasonRepoLeft+": /mnt/usb/repo"; got != want {
		t.Errorf("truncateRunErr = %q, want %q", got, want)
	}
}
