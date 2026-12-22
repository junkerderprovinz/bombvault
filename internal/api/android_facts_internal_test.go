package api

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// notingRunner answers what an install needs and keeps the commands it ran.
type notingRunner struct{ ran *[]string }

func (r notingRunner) Run(_ context.Context, name string, args ...string) (string, error) {
	line := name + " " + strings.Join(args, " ")
	*r.ran = append(*r.ran, line)
	switch {
	case strings.Contains(line, "install-create"):
		return "Success: created install session [1]", nil
	case strings.Contains(line, "install-commit"):
		return "Success", nil
	}
	return "", nil
}

func TestAnAppThatIsGoneComesBackWithItsStoreAndSaysWhatItNeeds(t *testing.T) {
	f := rootedPhone(t)
	var apk bytes.Buffer
	w := zip.NewWriter(&apk)
	if _, err := w.Create("lib/arm64-v8a/libone.so"); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	f.write("org.notes", map[string]string{"apk/base.apk": apk.String()})
	app := f.phoneApp("org.notes", "Notes", "1.0", 1)
	app.MinSDK, app.Installer = 28, "com.android.vending"
	f.install(app)
	if res := f.do(http.MethodPost, "/api/android/apps/backup", map[string]any{"packages": []string{"org.notes"}, "parts": []string{"apk"}}); res["ok"] != true {
		t.Fatalf("backup: %v", res)
	}
	f.runEnd()
	v := f.do(http.MethodGet, "/api/android/versions", nil)["versions"].([]any)[0].(map[string]any)
	if v["minSdk"] != float64(28) || !reflect.DeepEqual(v["abis"], []any{"arm64-v8a"}) {
		t.Fatalf("the backup does not say what the app needs: %v", v)
	}

	f.install()
	var ran []string
	f.svc.SetAndroidRunner(notingRunner{&ran})
	if res := f.do(http.MethodPost, "/api/android/apps/restore", map[string]any{"versions": []any{v["id"]}}); res["ok"] != true {
		t.Fatalf("restore: %v", res)
	}
	f.runEnd()
	if !slices.Contains(ran, "/system/bin/pm install-create -r -d -i com.android.vending") {
		t.Fatalf("ran %q", ran)
	}
}
