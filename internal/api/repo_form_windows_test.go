package api

import (
	"errors"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/store"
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

func TestASetFolderIsRefusedInTheWordsOfARepositoryLocation(t *testing.T) {
	s := &Service{cfg: config.Config{HostMountRoot: "/"}}
	for p, code := range map[string]string{
		`\\nas\share\src`: "location-network-share",
		"//nas/share/src": "location-network-share",
		`C:\Users\x\src`:  "location-not-on-drive",
		"C:/Users/x/src":  "location-not-on-drive",
	} {
		err := s.validateFileSet(store.FileSet{Name: "src", Path: p}, false)
		if got := failEnvelope(err)["code"]; got != code {
			t.Errorf("set path %s: code %v (%v), want %s", p, got, err, code)
		}
	}
}

func TestASetFolderIsRefusedAsTheFolderToBackUp(t *testing.T) {
	s := &Service{cfg: config.Config{HostMountRoot: "/"}}
	for _, p := range []string{`C:\Users\x\src`, `\\nas\share\src`} {
		msg, _ := failEnvelope(s.validateFileSet(store.FileSet{Name: "src", Path: p}, false))["error"].(string)
		if strings.Contains(msg, "storage location") || strings.Contains(msg, "hold backups") || !strings.Contains(msg, "back") {
			t.Errorf("set path %s: %q", p, msg)
		}
	}
}
