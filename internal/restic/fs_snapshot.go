package restic

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// windowsHost says whether restic runs on Windows, the only system on which
// restic takes a shadow copy or tells cloud placeholders from real files. The
// flags for both are refused elsewhere.
var windowsHost = runtime.GOOS == "windows"

// ErrFSSnapshot marks a backup restic refused because it could not take the
// shadow copy it was told to read from.
var ErrFSSnapshot = errors.New("the shadow copy could not be taken")

type fsSnapshotErr struct{ msg string }

func (e *fsSnapshotErr) Error() string        { return e.msg }
func (e *fsSnapshotErr) Is(target error) bool { return target == ErrFSSnapshot }

// vssRe matches restic's words for a shadow copy it could not take, from the
// missing privilege it checks first to the errors of the VSS service itself.
var vssRe = regexp.MustCompile(`\bVSS\b|use-fs-snapshot`)

func fsSnapshotFailed(stderr string) bool { return vssRe.MatchString(stderr) }

// windowsBackupFlags are the backup flags only restic on Windows knows.
func windowsBackupFlags(m Mode) []string {
	if !windowsHost {
		return nil
	}
	var args []string
	if m.ExcludeCloudFiles {
		args = append(args, "--exclude-cloud-files")
	}
	if m.FSSnapshot {
		args = append(args, "--use-fs-snapshot")
	}
	return args
}

// fsSnapshotWarning is the warning of a backup that had to be read without
// its shadow copy, with restic's reason for the failed one.
func fsSnapshotWarning(reason string) string {
	reason = strings.TrimPrefix(reason, "restic backup failed: ")
	return "backed up without a shadow copy, so files other programs had open may be missing (" + reason + ")"
}

// BundledBin returns the absolute path of the restic shipped next to the
// running program. An absolute path keeps Windows from resolving the name
// against the working directory or PATH.
func BundledBin() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	name := "restic"
	if runtime.GOOS == "windows" {
		name = "restic.exe"
	}
	return filepath.Join(filepath.Dir(exe), name), nil
}
