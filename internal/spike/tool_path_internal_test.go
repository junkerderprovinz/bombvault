package spike

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestResticAndRcloneProbesStartTheConfiguredPrograms(t *testing.T) {
	deps := Deps{
		Restic: filepath.Join(t.TempDir(), "librestic.so"),
		Rclone: filepath.Join(t.TempDir(), "librclone.so"),
	}
	if _, err := probeRestic(deps); err == nil || !strings.Contains(err.Error(), "librestic.so") {
		t.Errorf("restic probe error = %v, want the failure of starting the configured program", err)
	}
	if _, err := probeRclone(deps); err == nil || !strings.Contains(err.Error(), "librclone.so") {
		t.Errorf("rclone probe error = %v, want the failure of starting the configured program", err)
	}
}

func TestQemuImgIsNotLookedUpOnAPhone(t *testing.T) {
	_, err := probeQemuImg(Deps{Phone: true})
	if err == nil || strings.Contains(err.Error(), "not found") {
		t.Fatalf("err = %v, want a plain answer that a phone has none", err)
	}
}
