package androidapps_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/androidapps"
)

const appsJSON = `[
  {"package":"org.example.notes","label":"Notes","versionName":"2.1","versionCode":21,"uid":10231,"system":false,
   "apks":["/data/app/~~x/org.example.notes-1/base.apk","/data/app/~~x/org.example.notes-1/split_config.arm64_v8a.apk"],
   "dataDir":"/data/user/0/org.example.notes","deviceProtectedDataDir":"/data/user_de/0/org.example.notes","icon":"icons/org.example.notes.png","lastUpdateTime":1700000000000,"firstInstallTime":1600000000000},
  {"package":"com.android.settings","label":"Settings","versionName":"14","versionCode":34,"uid":1000,"system":true,
   "apks":["/system/priv-app/Settings/Settings.apk"],"dataDir":"/data/user/0/com.android.settings"}
]`

func writeApps(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "android"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "android", "apps.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestLoadReadsEveryField(t *testing.T) {
	apps, err := androidapps.Load(writeApps(t, appsJSON))
	if err != nil {
		t.Fatal(err)
	}
	if len(apps) != 2 {
		t.Fatalf("got %d apps, want 2", len(apps))
	}
	a := apps[0]
	if a.Package != "org.example.notes" || a.Label != "Notes" || a.VersionName != "2.1" || a.VersionCode != 21 || a.UID != 10231 || a.System {
		t.Fatalf("first app parsed wrong: %+v", a)
	}
	if len(a.APKs) != 2 || a.DeviceProtectedDataDir != "/data/user_de/0/org.example.notes" || a.Icon != "icons/org.example.notes.png" {
		t.Fatalf("first app lists wrong: %+v", a)
	}
	if !apps[1].System {
		t.Fatalf("second app must be a system app: %+v", apps[1])
	}
}

func TestLoadWithoutFileIsEmptyNotAnError(t *testing.T) {
	apps, err := androidapps.Load(t.TempDir())
	if err != nil || len(apps) != 0 {
		t.Fatalf("got %v, %v; want no apps and no error", apps, err)
	}
}

func TestLoadRejectsBrokenJSON(t *testing.T) {
	if _, err := androidapps.Load(writeApps(t, `{"not":"a list"}`)); err == nil {
		t.Fatal("a file that is no list must be an error")
	}
}

func TestLoadDropsEntriesWithoutPackageAndRepeats(t *testing.T) {
	apps, err := androidapps.Load(writeApps(t, `[{"package":""},{"package":"a.b","label":"A"},{"package":"a.b","label":"again"}]`))
	if err != nil {
		t.Fatal(err)
	}
	if len(apps) != 1 || apps[0].Label != "A" {
		t.Fatalf("got %+v, want the first a.b only", apps)
	}
}

func TestPartPaths(t *testing.T) {
	a := androidapps.App{
		Package: "org.example.notes", APKs: []string{"/data/app/x/base.apk"},
		DataDir: "/data/user/0/org.example.notes", DeviceProtectedDataDir: "/data/user_de/0/org.example.notes",
	}
	storage := "/storage/emulated/0"
	cases := map[androidapps.Part][]string{
		androidapps.PartAPK:        {"/data/app/x/base.apk"},
		androidapps.PartData:       {"/data/user/0/org.example.notes"},
		androidapps.PartDeviceData: {"/data/user_de/0/org.example.notes"},
		androidapps.PartExternal:   {"/storage/emulated/0/Android/data/org.example.notes"},
		androidapps.PartMedia:      {"/storage/emulated/0/Android/media/org.example.notes", "/storage/emulated/0/Android/obb/org.example.notes"},
	}
	for part, want := range cases {
		got := a.PartPaths(part, storage)
		if len(got) != len(want) {
			t.Fatalf("%s: got %v, want %v", part, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%s: got %v, want %v", part, got, want)
			}
		}
	}
}

func TestPartPathsFallBackToStandardDataFolders(t *testing.T) {
	a := androidapps.App{Package: "a.b"}
	if got := a.PartPaths(androidapps.PartData, "/s"); len(got) != 1 || got[0] != "/data/data/a.b" {
		t.Fatalf("data fallback: %v", got)
	}
	if got := a.PartPaths(androidapps.PartDeviceData, "/s"); len(got) != 1 || got[0] != "/data/user_de/0/a.b" {
		t.Fatalf("device data fallback: %v", got)
	}
}

func TestParseParts(t *testing.T) {
	got, err := androidapps.ParseParts([]string{"data", "apk", "data"})
	if err != nil || len(got) != 2 || got[0] != androidapps.PartAPK || got[1] != androidapps.PartData {
		t.Fatalf("got %v, %v; want apk and data in the fixed order, once each", got, err)
	}
	if _, err := androidapps.ParseParts([]string{"photos"}); err == nil {
		t.Fatal("an unknown part must be refused")
	}
	if _, err := androidapps.ParseParts(nil); err == nil {
		t.Fatal("no part at all must be refused")
	}
}

func TestRawStorageIsTheMediaFolderOfTheSameUser(t *testing.T) {
	cases := map[string]string{
		"/storage/emulated/0":  "/data/media/0",
		"/storage/emulated/10": "/data/media/10",
		"/storage/emulated/0/": "/data/media/0",
		"/sdcard":              "",
		"/storage/ABCD-1234":   "",
		"":                     "",
	}
	for storage, want := range cases {
		if got := androidapps.RawStorage(storage); got != want {
			t.Errorf("RawStorage(%q) = %q, want %q", storage, got, want)
		}
	}
}

func TestLoadReadsWhenAnAppWasInstalledAndUpdated(t *testing.T) {
	apps, err := androidapps.Load(writeApps(t, appsJSON))
	if err != nil {
		t.Fatal(err)
	}
	if apps[0].UpdatedAt != 1700000000000 || apps[0].InstalledAt != 1600000000000 || apps[1].UpdatedAt != 0 {
		t.Fatalf("got %d %d %d", apps[0].UpdatedAt, apps[0].InstalledAt, apps[1].UpdatedAt)
	}
}
