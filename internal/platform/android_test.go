package platform_test

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/platform"
)

func TestDetectTakesAndroidFromTheOverride(t *testing.T) {
	if got := platform.Detect(context.Background(), "android", t.TempDir()); got != platform.KindAndroid {
		t.Fatalf("Detect = %q, want %q", got, platform.KindAndroid)
	}
}

func TestAndroidHasNoContainersAndKeepsPathsUnderTheMountRoot(t *testing.T) {
	p := platform.Android{}
	if p.Kind() != platform.KindAndroid {
		t.Fatalf("Kind = %q", p.Kind())
	}
	if got := p.AppdataFallback("/storage/emulated/0", "x"); got != "" {
		t.Fatalf("AppdataFallback = %q, want none", got)
	}
	if got := p.ForeignContainerDestBase("/storage/emulated/0"); got != "/storage/emulated/0" {
		t.Fatalf("ForeignContainerDestBase = %q", got)
	}
	if err := p.ReconcileContainerUpdateStatus(context.Background(), nil, "x"); err != nil {
		t.Fatal(err)
	}
}

func TestShortcutsAreTheFoldersAPhoneKeepsItsFilesIn(t *testing.T) {
	got := platform.AndroidShortcuts()
	want := []string{"DCIM", "Pictures", "Documents", "Download", "Android/media/com.whatsapp/WhatsApp/Media"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestUseToolsPutsRcloneUnderItsOwnNameOnPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links need no privilege on the phone only")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "libbvrclone.so")
	if err := os.WriteFile(bin, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", "/usr/bin")
	if err := platform.UseTools(filepath.Join(dir, "data"), bin); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "data", "tools", "rclone")
	if target, err := os.Readlink(link); err != nil || target != bin {
		t.Fatalf("link %q -> %q, %v", link, target, err)
	}
	if !strings.HasPrefix(os.Getenv("PATH"), filepath.Join(dir, "data", "tools")+string(os.PathListSeparator)) {
		t.Fatalf("PATH = %q", os.Getenv("PATH"))
	}
	if err := platform.UseTools(filepath.Join(dir, "data"), bin); err != nil {
		t.Fatalf("a second start must work too: %v", err)
	}
}

func TestUseToolsWithoutRcloneChangesNothing(t *testing.T) {
	t.Setenv("PATH", "/usr/bin")
	if err := platform.UseTools(t.TempDir(), ""); err != nil || os.Getenv("PATH") != "/usr/bin" {
		t.Fatalf("err %v, PATH %q", err, os.Getenv("PATH"))
	}
}
