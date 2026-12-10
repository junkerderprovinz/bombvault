package desktop

import (
	"bytes"
	"strings"
	"testing"
)

func TestInstallImagerRefusesACopyOutsideProgramFiles(t *testing.T) {
	var out bytes.Buffer
	if code := CLI([]string{"install-imager"}, &out, &out, Tools{}, true); code != 1 {
		t.Fatalf("install-imager = %d: %s", code, out.String())
	}
	if !strings.Contains(out.String(), "Program Files") {
		t.Fatalf("install-imager said %q", out.String())
	}
}

func TestTheUsageNamesTheImagerCommands(t *testing.T) {
	var out bytes.Buffer
	if code := CLI(nil, &out, &out, Tools{}, true); code != 2 || !strings.Contains(out.String(), "install-imager") {
		t.Fatalf("usage = %d: %s", code, out.String())
	}
}
