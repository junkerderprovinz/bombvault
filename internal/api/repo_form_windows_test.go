package api

import (
	"errors"
	"testing"
)

// restic waits many minutes on a location Windows cannot reach the way it is
// written, so only a folder on a drive gets through.
func TestAWindowsLocationIsAFolderOnADrive(t *testing.T) {
	for loc, want := range map[string]error{
		`\\nas\share\repo`: errLocationNetworkShare,
		"//nas/share/repo": errLocationNetworkShare,
		`C\Users\x\repo`:   errLocationNotOnDrive,
		`C:\Users\x\repo`:  errLocationNotOnDrive,
		"C:/Users/x/repo":  errLocationNotOnDrive,
		"Users/x/repo":     errLocationNotOnDrive,
		"C/Users/x/repo":   nil,
		"d/backup":         nil,
		"s3:host/bucket":   nil,
	} {
		err := staticNamedRepoRefusals(loc, "/", "/")
		if want == nil && err != nil || want != nil && !errors.Is(err, want) {
			t.Errorf("staticNamedRepoRefusals(%s) = %v, want %v", loc, err, want)
		}
	}
	for _, want := range []error{errLocationNetworkShare, errLocationNotOnDrive} {
		if placementCode(want) == "" {
			t.Errorf("%v carries no code for the page", want)
		}
	}
}
