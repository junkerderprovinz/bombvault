package desktop

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func fakeMSI(t *testing.T) string {
	t.Helper()
	msi := filepath.Join(t.TempDir(), winfspMSI)
	if err := os.WriteFile(msi, []byte("msi"), 0o600); err != nil {
		t.Fatal(err)
	}
	return msi
}

func TestWinFspIsLeftAloneWhenInstalled(t *testing.T) {
	called := false
	err := ensureWinFsp(true, filepath.Join(t.TempDir(), winfspMSI), func(...string) (int, error) {
		called = true
		return 0, nil
	})
	if err != nil || called {
		t.Fatalf("err = %v, msiexec called = %v", err, called)
	}
}

func TestWinFspIsInstalledQuietlyWhenMissing(t *testing.T) {
	msi := fakeMSI(t)
	var got []string
	err := ensureWinFsp(false, msi, func(args ...string) (int, error) {
		got = args
		return 0, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"/i", msi, "/qn", "/norestart"}; !reflect.DeepEqual(got, want) {
		t.Errorf("msiexec ran with %v, want %v", got, want)
	}
}

func TestWinFspNeedingARestartCountsAsInstalled(t *testing.T) {
	for _, code := range []int{1641, 3010} {
		if err := ensureWinFsp(false, fakeMSI(t), func(...string) (int, error) { return code, nil }); err != nil {
			t.Errorf("code %d: %v", code, err)
		}
	}
}

func TestAFailedWinFspInstallIsReported(t *testing.T) {
	if err := ensureWinFsp(false, fakeMSI(t), func(...string) (int, error) { return 1603, nil }); err == nil {
		t.Error("exit code 1603 gave no error")
	}
}

func TestMissingWinFspInstallerIsReported(t *testing.T) {
	err := ensureWinFsp(false, filepath.Join(t.TempDir(), winfspMSI), func(...string) (int, error) {
		t.Error("msiexec ran without an installer")
		return 0, nil
	})
	if err == nil {
		t.Error("no error without the installer")
	}
}

func TestWinFspLibraryIsLookedUpInItsBinFolder(t *testing.T) {
	dir := t.TempDir()
	if winfspLibraryIn(dir, "winfsp-x64.dll") {
		t.Fatal("an empty folder holds the library")
	}
	if err := os.MkdirAll(filepath.Join(dir, "bin"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bin", "winfsp-x64.dll"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if !winfspLibraryIn(dir, "winfsp-x64.dll") {
		t.Error("the library is not found")
	}
}
