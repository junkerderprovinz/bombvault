//go:build linux || windows

package vault

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The protection is only worth something against an account that is no
// administrator, so the test runs as one against a service the workflow
// installed, with a real restic.
func TestProtectedFolderHoldsAgainstTheUser(t *testing.T) {
	if os.Getenv("BOMBVAULT_VAULT_TESTS") != "1" {
		t.Skip("needs the installed service and an unprivileged account, see .github/workflows/vault.yml")
	}
	if elevated() {
		t.Fatal("this test has to run as an unprivileged user")
	}
	restic := os.Getenv("RESTIC")
	if restic == "" {
		t.Fatal("RESTIC names the restic program")
	}
	if err := CheckOwner(Port); err != nil {
		t.Fatalf("the service does not hold the port: %v", err)
	}

	repo := "rest:" + Address() + "/lab"
	env := append(os.Environ(), "RESTIC_PASSWORD=lab", "RESTIC_CACHE_DIR="+t.TempDir())
	run := func(args ...string) ([]byte, error) {
		cmd := exec.Command(restic, append([]string{"-r", repo}, args...)...) //nolint:gosec // G204: the test's own restic
		cmd.Env = env
		var out bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &out
		err := cmd.Run()
		return out.Bytes(), err
	}
	mustRun := func(args ...string) []byte {
		t.Helper()
		out, err := run(args...)
		if err != nil {
			t.Fatalf("restic %v: %v\n%s", args, err, out)
		}
		return out
	}

	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "file.txt"), []byte("precious"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustRun("init")
	mustRun("backup", src)
	id := snapshotID(t, mustRun("snapshots", "--json"))

	for _, args := range [][]string{{"forget", id}, {"forget", "--prune", id}} {
		if out, err := run(args...); err == nil {
			t.Errorf("restic %v went through:\n%s", args, out)
		}
	}

	vaultDir := Dir()
	for name, attempt := range map[string]func() error{
		"remove the test file":    func() error { return os.Remove(Canary(vaultDir)) },
		"overwrite the test file": func() error { return os.WriteFile(Canary(vaultDir), []byte("x"), 0o600) },
		"remove a snapshot file":  func() error { return os.Remove(filepath.Join(vaultDir, "lab", "snapshots", id)) },
		"overwrite the config":    func() error { return os.WriteFile(filepath.Join(vaultDir, "lab", "config"), []byte("x"), 0o600) },
		"remove the whole folder": func() error { return os.RemoveAll(vaultDir) },
	} {
		if err := attempt(); err == nil {
			t.Errorf("could %s", name)
		}
	}

	if got := snapshotID(t, mustRun("snapshots", "--json")); got != id {
		t.Errorf("the snapshot is %s, want %s", got, id)
	}
	mustRun("check")
}

func snapshotID(t *testing.T, out []byte) string {
	t.Helper()
	var snaps []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(out, &snaps); err != nil || len(snaps) != 1 {
		t.Fatalf("want one snapshot, got %s (%v)", out, err)
	}
	return snaps[0].ID
}
