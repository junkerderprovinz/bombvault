package androidapps_test

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/androidapps"
)

func apkWith(t *testing.T, name string, entries ...string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), name)
	out, err := os.Create(file) //nolint:gosec // G304: a file of the test
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close() //nolint:errcheck // the zip writer reports a failed write
	w := zip.NewWriter(out)
	for _, e := range entries {
		if _, err := w.Create(e); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestTheBackupOfAnAppSaysWhatItNeedsAndWhereItCameFrom(t *testing.T) {
	e, l, _, _ := newEngine(t)
	app := notes
	app.VersionCode, app.VersionName, app.MinSDK, app.Installer = 7, "1.2, beta", 26, "org.fdroid.fdroid"
	app.APKs = []string{
		apkWith(t, "base.apk", "AndroidManifest.xml", "lib/README"),
		apkWith(t, "split.apk", "lib/x86_64/libone.so", "lib/arm64-v8a/libone.so", "lib/arm64-v8a/libtwo.so"),
	}
	if _, err := e.BackupApp(context.Background(), app, []androidapps.Part{androidapps.PartAPK, androidapps.PartData}); err != nil {
		t.Fatal(err)
	}
	_, rest, _ := strings.Cut(l.lines[l.index("restic backup")], " tags=")
	tags, _, _ := strings.Cut(rest, " exclude=")
	want := androidapps.Facts{VersionCode: 7, VersionName: "1.2  beta", MinSDK: 26, ABIs: []string{"arm64-v8a", "x86_64"}, Installer: "org.fdroid.fdroid"}
	if got := androidapps.FactsOf(strings.Split(tags, ",")); !reflect.DeepEqual(got, want) {
		t.Fatalf("facts %+v, want %+v, out of %s", got, want, tags)
	}
}

func TestABackupWithoutFactsHasNone(t *testing.T) {
	if got := androidapps.FactsOf([]string{"app:org.example.notes", "app:org.example.notes:apk"}); !reflect.DeepEqual(got, androidapps.Facts{}) {
		t.Fatalf("facts %+v", got)
	}
}

func TestARestoredAppBelongsToTheStoreItCameFrom(t *testing.T) {
	for name, tc := range map[string]struct{ installer, command string }{
		"from a store": {"com.android.vending", "/system/bin/pm install-create -r -d -i com.android.vending"},
		"from a file":  {"", "/system/bin/pm install-create -r -d"},
	} {
		t.Run(name, func(t *testing.T) {
			e, l, _, repo := newEngine(t)
			repo.files["apk1"] = []string{"data/app/x/base.apk"}
			app := notes
			app.Installer = tc.installer
			if err := e.RestoreAppFrom(context.Background(), app, map[androidapps.Part]string{androidapps.PartAPK: "apk1"}); err != nil {
				t.Fatal(err)
			}
			if got := l.lines[l.index("/system/bin/pm install-create")]; got != tc.command {
				t.Fatalf("ran %q, want %q", got, tc.command)
			}
		})
	}
}
