package androidapps_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/androidapps"
)

const wifiStore = `<?xml version='1.0' encoding='utf-8' standalone='yes' ?>
<WifiConfigStoreData>
<int name="Version" value="3" />
<NetworkList>
<Network>
<WifiConfiguration>
<string name="ConfigKey">&quot;Home &amp; Net&quot;WPA_PSK</string>
<string name="SSID">&quot;Home &amp; Net&quot;</string>
<string name="PreSharedKey">&quot;correct horse&quot;</string>
</WifiConfiguration>
</Network>
<Network>
<WifiConfiguration>
<string name="ConfigKey">&quot;Cafe&quot;NONE</string>
<string name="SSID">&quot;Cafe&quot;</string>
<null name="PreSharedKey" />
</WifiConfiguration>
</Network>
<Network>
<WifiConfiguration>
<string name="ConfigKey">&quot;Fast&quot;SAE</string>
<string name="SSID">&quot;Fast&quot;</string>
<string name="PreSharedKey">&quot;sae secret&quot;</string>
</WifiConfiguration>
</Network>
<Network>
<WifiConfiguration>
<string name="ConfigKey">&quot;Office&quot;WPA_EAP</string>
<string name="SSID">&quot;Office&quot;</string>
<null name="PreSharedKey" />
<WifiEnterpriseConfiguration>
<string name="Identity">me</string>
</WifiEnterpriseConfiguration>
</WifiConfiguration>
</Network>
<Network>
<WifiConfiguration>
<string name="ConfigKey">476f6f64WPA_PSK</string>
<string name="SSID">476f6f64</string>
<string name="PreSharedKey">&quot;hex ssid&quot;</string>
</WifiConfiguration>
</Network>
</NetworkList>
</WifiConfigStoreData>
`

func TestSavedNetworksAreReadWithTheirSecurityAndPassphrase(t *testing.T) {
	nets, skipped, err := androidapps.ParseWifiStore(strings.NewReader(wifiStore))
	if err != nil {
		t.Fatal(err)
	}
	got := fmt.Sprintf("%v", []androidapps.WifiNetwork{nets[0], nets[1], nets[2]})
	if len(nets) != 3 || nets[0].SSID != "Home & Net" || nets[0].Security != "wpa2" || nets[0].Passphrase != "correct horse" ||
		nets[1].SSID != "Cafe" || nets[1].Security != "open" || nets[1].Passphrase != "" ||
		nets[2].SSID != "Fast" || nets[2].Security != "wpa3" {
		t.Fatalf("nets %s", got)
	}
	if skipped != 2 {
		t.Fatalf("skipped = %d, want the enterprise and the hex named network", skipped)
	}
}

func TestPrintingANetworkNeverShowsItsPassphrase(t *testing.T) {
	n := androidapps.WifiNetwork{SSID: "Home", Security: "wpa2", Passphrase: "correct horse"}
	for _, s := range []string{fmt.Sprintf("%v", n), fmt.Sprintf("%+v", n), fmt.Sprintf("%s", n), fmt.Sprintf("%#v", n)} { //nolint:staticcheck // S1025: a verb can print what another hides
		if strings.Contains(s, "correct horse") {
			t.Fatalf("leaked in %q", s)
		}
	}
}

func wifiEngine(t *testing.T) (*androidapps.Engine, *log, *fakeRunner, *fakeRepo) {
	t.Helper()
	e, l, run, repo := newEngine(t)
	store := filepath.Join(t.TempDir(), "WifiConfigStore.xml")
	if err := os.WriteFile(store, []byte(wifiStore), 0o600); err != nil {
		t.Fatal(err)
	}
	e.WifiStores = []string{filepath.Join(t.TempDir(), "missing.xml"), store}
	return e, l, run, repo
}

func TestBackingUpWifiStoresTheNetworksAsOneSnapshotAndLeavesNoFileBehind(t *testing.T) {
	e, l, _, _ := wifiEngine(t)
	app := androidapps.App{Package: androidapps.WifiPackage}
	rep, err := e.BackupApp(context.Background(), app, []androidapps.Part{androidapps.PartWifi})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Parts) != 1 || rep.Parts[0].Snapshot == "" {
		t.Fatalf("report %+v", rep)
	}
	if at := l.index("restic backup "); at < 0 || !strings.Contains(l.lines[at], "tags=app:wifi,app:wifi:wifi") {
		t.Fatalf("log %v", l.lines)
	}
	left, _ := filepath.Glob(filepath.Join(e.Scratch, "*", "*"))
	if len(left) != 0 {
		t.Fatalf("the passphrases stay on disk: %v", left)
	}
}

func TestBackingUpWifiWithoutAReadableStoreIsAnError(t *testing.T) {
	e, _, _, _ := newEngine(t)
	e.WifiStores = []string{filepath.Join(t.TempDir(), "missing.xml")}
	_, err := e.BackupApp(context.Background(), androidapps.App{Package: androidapps.WifiPackage}, []androidapps.Part{androidapps.PartWifi})
	if err == nil {
		t.Fatal("want an error")
	}
}

const savedNetworks = `[{"ssid":"Home & Net","security":"wpa2","passphrase":"correct horse"},{"ssid":"Cafe","security":"open"},{"ssid":"Old","security":"wpa3","passphrase":"old secret"}]`

func restoreWifiFixture(t *testing.T, listing string) (*androidapps.Engine, *log, *fakeRunner) {
	t.Helper()
	e, l, run, repo := newEngine(t)
	run.out["/system/bin/cmd wifi list-networks"] = listing
	repo.latest["app:wifi,app:wifi:wifi"] = "s-wifi"
	repo.files["s-wifi"] = []string{"/wifi/networks.json"}
	repo.content = map[string]string{"/wifi/networks.json": savedNetworks}
	return e, l, run
}

func TestRestoringWifiAddsOnlyTheNetworksThePhoneDoesNotKnow(t *testing.T) {
	e, l, _ := restoreWifiFixture(t, "Network Id      SSID                         Security type\n0               Cafe                         open\n")
	err := e.RestoreApp(context.Background(), androidapps.App{Package: androidapps.WifiPackage}, []androidapps.Part{androidapps.PartWifi})
	if err != nil {
		t.Fatal(err)
	}
	if l.index("/system/bin/cmd wifi add-network Home & Net wpa2 correct horse") < 0 ||
		l.index("/system/bin/cmd wifi add-network Old wpa3 old secret") < 0 {
		t.Fatalf("log %v", l.lines)
	}
	if l.index("/system/bin/cmd wifi add-network Cafe") >= 0 {
		t.Fatalf("a known network was added again: %v", l.lines)
	}
	for _, line := range l.lines {
		if strings.Contains(line, "set-wifi-enabled") || strings.Contains(line, "svc wifi") {
			t.Fatalf("Wi-Fi was switched: %v", l.lines)
		}
	}
}

func TestAnOpenNetworkIsAddedWithoutAPassphrase(t *testing.T) {
	e, l, _ := restoreWifiFixture(t, "")
	if err := e.RestoreApp(context.Background(), androidapps.App{Package: androidapps.WifiPackage}, []androidapps.Part{androidapps.PartWifi}); err != nil {
		t.Fatal(err)
	}
	if l.index("/system/bin/cmd wifi add-network Cafe open") < 0 {
		t.Fatalf("log %v", l.lines)
	}
	for _, line := range l.lines {
		if strings.HasPrefix(line, "/system/bin/cmd wifi add-network Cafe") && strings.TrimSpace(line) != "/system/bin/cmd wifi add-network Cafe open" {
			t.Fatalf("extra arguments: %q", line)
		}
	}
}

func TestAPhoneThatCannotAddNetworksIsNotedOnceAndNoPassphraseIsInTheNote(t *testing.T) {
	e, l, run := restoreWifiFixture(t, "")
	run.err = map[string]error{"/system/bin/cmd wifi add-network": fmt.Errorf("Unknown command: add-network correct horse")}
	var seen []string
	e.Note = func(s string) { seen = append(seen, s) }
	err := e.RestoreApp(context.Background(), androidapps.App{Package: androidapps.WifiPackage}, []androidapps.Part{androidapps.PartWifi})
	if err != nil {
		t.Fatal(err)
	}
	tries := 0
	for _, line := range l.lines {
		if strings.HasPrefix(line, "/system/bin/cmd wifi add-network") {
			tries++
		}
	}
	if tries != 1 || len(seen) != 1 {
		t.Fatalf("tries %d notes %v", tries, seen)
	}
	for _, s := range append(seen, fmt.Sprint(err)) {
		if strings.Contains(s, "correct horse") || strings.Contains(s, "old secret") {
			t.Fatalf("passphrase in %q", s)
		}
	}
}

func TestRestoringWifiLeavesNoPassphraseInTheScratchFolder(t *testing.T) {
	e, _, _ := restoreWifiFixture(t, "")
	if err := e.RestoreApp(context.Background(), androidapps.App{Package: androidapps.WifiPackage}, []androidapps.Part{androidapps.PartWifi}); err != nil {
		t.Fatal(err)
	}
	left, _ := filepath.Glob(filepath.Join(e.Scratch, "*"))
	if len(left) != 0 {
		t.Fatalf("left behind: %v", left)
	}
}

func TestWifiCommandsAreStartedByAbsolutePath(t *testing.T) {
	e, l, _ := restoreWifiFixture(t, "")
	if err := e.RestoreApp(context.Background(), androidapps.App{Package: androidapps.WifiPackage}, []androidapps.Part{androidapps.PartWifi}); err != nil {
		t.Fatal(err)
	}
	for _, line := range l.lines {
		if !strings.HasPrefix(line, "restic ") && !strings.HasPrefix(line, "/system/bin/") {
			t.Errorf("%q is started by name, which Android 10 and 11 kill with SIGSYS", line)
		}
	}
}
