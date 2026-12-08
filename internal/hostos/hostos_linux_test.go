package hostos

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOsReleaseTakesThePrettyName(t *testing.T) {
	path := filepath.Join(t.TempDir(), "os-release")
	body := "NAME=\"Ubuntu\"\nPRETTY_NAME=\"Ubuntu 24.04.1 LTS\"\nID=ubuntu\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := osRelease(path); got != "Ubuntu 24.04.1 LTS" {
		t.Errorf("osRelease = %q", got)
	}
}

func TestOsReleaseOfAMissingFileIsEmpty(t *testing.T) {
	if got := osRelease(filepath.Join(t.TempDir(), "none")); got != "" {
		t.Errorf("osRelease = %q", got)
	}
}
