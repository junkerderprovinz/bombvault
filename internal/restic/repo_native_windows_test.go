package restic

import (
	"slices"
	"strings"
	"testing"
	"time"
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

// A disk image goes to the folders' repository, which the store keeps as
// /C/...; the directory backups take that form as an absolute location.
func TestDirectoryBackupsTakeAStoredLocalRepo(t *testing.T) {
	r := Restic{Bin: t.TempDir() + `\no-restic.exe`}
	dir := t.TempDir()
	const repo = "/C/Users/x/BombVault Desktop/Backups/files"
	_, errs := r.BackupDir(t.Context(), repo, dir, nil, Mode{})
	_, errf := r.BackupDirFrom(t.Context(), repo, dir, "", nil, Mode{})
	_, erri := r.ImportDir(t.Context(), repo, dir, nil, time.Now(), Mode{})
	for name, err := range map[string]error{"BackupDir": errs, "BackupDirFrom": errf, "ImportDir": erri} {
		if err != nil && strings.Contains(err.Error(), "not absolute") {
			t.Errorf("%s refused %s: %v", name, repo, err)
		}
	}
}
