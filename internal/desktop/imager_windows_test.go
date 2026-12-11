package desktop

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/elevate"
	"github.com/junkerderprovinz/bombvault/internal/winsvc"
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

func TestTheImagerCardRefusesAPortableCopyBeforeAnyPrompt(t *testing.T) {
	err := imagerService{}.InstallImager(context.Background())
	if err == nil || !strings.Contains(err.Error(), "Program Files") {
		t.Fatalf("install from the test binary gave %v, want the Program Files rule", err)
	}
}

func TestTheImagerStateFollowsTheServiceAndTheAccount(t *testing.T) {
	running, err := winsvc.Imager.Running()
	if err != nil {
		t.Fatal(err)
	}
	if running {
		t.Skip("the imager service runs on this machine")
	}
	want := api.ImagerAdminsOnly
	if elevate.IsAdmin() {
		want = api.ImagerMissing
	}
	if got := (imagerService{}).ImagerState(context.Background()); got != want {
		t.Errorf("state = %s, want %s", got, want)
	}
}

func TestTheImagerServiceStartsAsAPlatformCommand(t *testing.T) {
	code, ok := PlatformCommand([]string{"serve-imager", "--no-such-flag"})
	if !ok || code != 2 {
		t.Fatalf("PlatformCommand(serve-imager) = %d, %v", code, ok)
	}
}
