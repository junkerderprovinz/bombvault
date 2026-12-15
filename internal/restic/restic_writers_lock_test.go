package restic

import (
	"slices"
	"testing"
)

func TestRepositoryWritersWaitOutAnotherProcessesLock(t *testing.T) {
	m := Mode{Encrypted: true, Password: "pw"}
	for name, args := range map[string][]string{
		"backup":        BackupArgs("/repo", []string{"/data"}, nil, m),
		"backup stdin":  BackupStdinArgs("/repo", "/db.sql", nil, m),
		"copy":          CopyArgs("/dest", "/src", nil, Limits{}, m),
		"prune":         PruneArgs("/repo", m),
		"forget":        ForgetArgs("/repo", []string{"abc"}, false, m),
		"forget policy": ForgetPolicyArgs("/repo", RetentionPolicy{KeepLast: 3}, m, []string{"container:a"}, false),
	} {
		if !slices.Contains(args, "--retry-lock") {
			t.Errorf("%s args %v lack --retry-lock, so a prune and a backup of a shared repository would fail instead of waiting", name, args)
		}
		if slices.Contains(args, "--no-lock") {
			t.Errorf("%s args %v skip the repository lock", name, args)
		}
	}
}
