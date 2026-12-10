package desktop

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallImagerNamesAHelperTheAppLacks(t *testing.T) {
	var out bytes.Buffer
	missing := filepath.Join(t.TempDir(), "bombvault-imager")
	if code := installImager(Tools{Imager: missing, Restic: missing}, &out); code != 1 {
		t.Fatalf("code = %d", code)
	}
	if !strings.Contains(out.String(), "missing bombvault-imager") {
		t.Fatalf("out = %q", out.String())
	}
}
