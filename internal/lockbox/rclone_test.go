package lockbox_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/lockbox"
)

const rcloneConf = "[cloud]\ntype = memory\n\n[nas]\ntype = local\n"

func TestTheRcloneConfigReadsBackInBothForms(t *testing.T) {
	sealed := lockbox.SealRclone(oldKey, []byte(rcloneConf))
	if strings.Contains(string(sealed), "cloud") {
		t.Fatal("the config is in the clear")
	}
	for name, conf := range map[string][]byte{"sealed": sealed, "clear": []byte(rcloneConf)} {
		if got, err := lockbox.OpenRclone(oldKey, conf); err != nil || string(got) != rcloneConf {
			t.Fatalf("%s: read %q, %v", name, got, err)
		}
	}
	if _, err := lockbox.OpenRclone(otherKey, sealed); err == nil {
		t.Fatal("another key opened it")
	}
}

func TestRcloneItselfReadsAndRewritesTheSealedConfig(t *testing.T) {
	bin, err := exec.LookPath("rclone")
	if err != nil {
		t.Skip("rclone is not on PATH")
	}
	path := filepath.Join(t.TempDir(), "rclone.conf")
	if err := os.WriteFile(path, lockbox.SealRclone(oldKey, []byte(rcloneConf)), 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) string {
		cmd := exec.Command(bin, args...) //nolint:gosec // the rclone of the test
		cmd.Env = append(os.Environ(), "RCLONE_CONFIG="+path, lockbox.RcloneEnv(oldKey))
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("rclone %v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	if out := run("listremotes"); !strings.Contains(out, "cloud:") || !strings.Contains(out, "nas:") {
		t.Fatalf("rclone lists %q", out)
	}
	run("config", "update", "nas", "description", "changed")
	raw := onDisk(t, path)
	if strings.Contains(string(raw), "changed") {
		t.Fatal("rclone wrote the config back in the clear")
	}
	if got, err := lockbox.OpenRclone(oldKey, raw); err != nil || !strings.Contains(string(got), "changed") {
		t.Fatalf("read %q, %v", got, err)
	}
}
