package restic

import (
	"slices"
	"testing"
)

// restic reads a location without a drive letter against the current drive,
// so a stored /C/... location has to reach it as C:\....
func TestALocalRepoReachesResticAsAWindowsPath(t *testing.T) {
	const want = `C:\Users\x\repo`
	backup := BackupArgs("/C/Users/x/repo", []string{`C:\data`}, nil, Mode{})
	if i := slices.Index(backup, "-r"); i < 0 || backup[i+1] != want {
		t.Errorf("backup argv = %q, want -r %s", backup, want)
	}
	copied := CopyArgs("/D/offsite", "/C/Users/x/repo", nil, Limits{}, Mode{})
	if i := slices.Index(copied, "--from-repo"); i < 0 || copied[i+1] != want {
		t.Errorf("copy argv = %q, want --from-repo %s", copied, want)
	}
	if i := slices.Index(copied, "-r"); i < 0 || copied[i+1] != `D:\offsite` {
		t.Errorf("copy argv = %q, want -r D:\\offsite", copied)
	}
	if remote := BackupArgs("s3:host/bucket", nil, nil, Mode{}); !slices.Contains(remote, "s3:host/bucket") {
		t.Errorf("a remote location changed: %q", remote)
	}
}
