package api_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const wifiXML = `<WifiConfigStoreData><NetworkList>
<Network><WifiConfiguration>
<string name="ConfigKey">&quot;Home&quot;WPA_PSK</string>
<string name="SSID">&quot;Home&quot;</string>
<string name="PreSharedKey">&quot;hunter22hunter&quot;</string>
</WifiConfiguration></Network>
<Network><WifiConfiguration>
<string name="ConfigKey">&quot;Cafe&quot;NONE</string>
<string name="SSID">&quot;Cafe&quot;</string>
<null name="PreSharedKey" />
</WifiConfiguration></Network>
</NetworkList></WifiConfigStoreData>`

func phoneWithWifi(t *testing.T, root bool) phone {
	t.Helper()
	p := newPhone(t, root)
	store := filepath.Join(t.TempDir(), "WifiConfigStore.xml")
	if err := os.WriteFile(store, []byte(wifiXML), 0o600); err != nil {
		t.Fatal(err)
	}
	p.svc.SetAndroidWifiStores([]string{store})
	return p
}

func TestTheWifiCardCountsTheSavedNetworksAndNothingElse(t *testing.T) {
	p := phoneWithWifi(t, true)
	_, raw := doRaw(t, p.h, http.MethodGet, "/api/android/wifi", "")
	if strings.Contains(raw, "hunter22hunter") {
		t.Fatalf("the passphrase is in the answer: %s", raw)
	}
	var m map[string]any
	_ = json.Unmarshal([]byte(raw), &m)
	if m["ok"] != true || m["saved"].(float64) != 2 || m["lastBackup"].(float64) != 0 {
		t.Fatalf("answer %v", m)
	}
}

func TestWifiNeedsRoot(t *testing.T) {
	p := phoneWithWifi(t, false)
	for _, path := range []string{"/api/android/wifi/backup", "/api/android/wifi/restore"} {
		if m := p.call(t, http.MethodPost, path, "{}"); m["ok"] != false {
			t.Fatalf("%s: %v", path, m)
		}
	}
	if len(p.log.snapshot()) != 0 {
		t.Fatalf("commands %v", p.log.snapshot())
	}
}

func TestBackingUpWifiMakesAVersionAndNeverShowsAPassphrase(t *testing.T) {
	p := phoneWithWifi(t, true)
	if m := p.call(t, http.MethodPost, "/api/android/wifi/backup", "{}"); m["ok"] != true {
		t.Fatalf("backup: %v", m)
	}
	run := p.finish(t)
	if len(run["errors"].([]any)) != 0 {
		t.Fatalf("run %v", run)
	}
	_, raw := doRaw(t, p.h, http.MethodGet, "/api/android/apps/wifi/versions", "")
	var m map[string]any
	_ = json.Unmarshal([]byte(raw), &m)
	if len(m["versions"].([]any)) != 1 {
		t.Fatalf("versions %v", m)
	}
	for _, path := range []string{"/api/android/wifi", "/api/android/status", "/api/android/apps/wifi/versions"} {
		if _, body := doRaw(t, p.h, http.MethodGet, path, ""); strings.Contains(body, "hunter22hunter") {
			t.Fatalf("%s shows the passphrase", path)
		}
	}
	if st := p.call(t, http.MethodGet, "/api/android/wifi", ""); st["lastBackup"].(float64) == 0 {
		t.Fatalf("status %v", st)
	}
}

func TestRestoringWifiWithoutABackupSaysSo(t *testing.T) {
	p := phoneWithWifi(t, true)
	if m := p.call(t, http.MethodPost, "/api/android/wifi/restore", "{}"); m["ok"] != false {
		t.Fatalf("restore: %v", m)
	}
}

func TestRestoringWifiPutsTheNewestBackupBack(t *testing.T) {
	p := phoneWithWifi(t, true)
	p.call(t, http.MethodPost, "/api/android/wifi/backup", "{}")
	p.finish(t)
	if m := p.call(t, http.MethodPost, "/api/android/wifi/restore", "{}"); m["ok"] != true {
		t.Fatalf("restore: %v", m)
	}
	for i := 0; i < 200; i++ {
		run := p.call(t, http.MethodGet, "/api/android/status", "")["run"].(map[string]any)
		if run["running"] == false && run["kind"] == "restore" {
			break
		}
	}
	found := false
	for _, l := range p.log.snapshot() {
		found = found || strings.HasPrefix(l, "restore snap ")
	}
	if !found {
		t.Fatalf("commands %v", p.log.snapshot())
	}
}

func TestTheRunCarriesItsNotes(t *testing.T) {
	p := newPhone(t, true)
	st := p.call(t, http.MethodGet, "/api/android/status", "")["run"].(map[string]any)
	if _, ok := st["notes"].([]any); !ok {
		t.Fatalf("run %v", st)
	}
}

func doRaw(t *testing.T, h http.Handler, method, path, body string) (int, string) {
	t.Helper()
	w, _ := doJSON(t, h, method, path, body)
	return w.Code, w.Body.String()
}
