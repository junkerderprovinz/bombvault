package programs

import (
	"fmt"
	"os"
	"testing"

	"golang.org/x/sys/windows/registry"
)

func TestTheUninstallListLeavesOutWhatWindowsDoes(t *testing.T) {
	root := fmt.Sprintf(`Software\BombVault test uninstall %d`, os.Getpid())
	t.Cleanup(func() { _ = registry.DeleteKey(registry.CURRENT_USER, root) })
	key := func(name string, texts map[string]string, numbers map[string]uint32) {
		k, _, err := registry.CreateKey(registry.CURRENT_USER, root+`\`+name, registry.SET_VALUE)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = k.Close() }()
		t.Cleanup(func() { _ = registry.DeleteKey(registry.CURRENT_USER, root+`\`+name) })
		for name, value := range texts {
			if err := k.SetExpandStringValue(name, value); err != nil {
				t.Fatal(err)
			}
		}
		for name, value := range numbers {
			if err := k.SetDWordValue(name, value); err != nil {
				t.Fatal(err)
			}
		}
	}
	key("listed", map[string]string{"DisplayName": "Listed", "UninstallString": "x", "DisplayIcon": `%SystemRoot%\a.exe`}, nil)
	key("fixed", nil, map[string]uint32{"NoRemove": 1})
	key("system", map[string]string{"UninstallString": "x"}, map[string]uint32{"SystemComponent": 1})
	key("update", map[string]string{"UninstallString": "x", "ParentKeyName": "listed"}, nil)
	key("stub", nil, nil)

	got := map[string]uninstallEntry{}
	eachKey(registry.CURRENT_USER, root, 0, func(name string, k registry.Key) { got[name] = uninstallEntryIn(k) })
	for name, part := range map[string]bool{"listed": false, "fixed": false, "system": true, "update": true, "stub": true} {
		if e, ok := got[name]; !ok || e.part != part {
			t.Errorf("%s: %+v, want part = %v", name, e, part)
		}
	}
	if e := got["listed"]; e.name != "Listed" || e.icon != os.Getenv("SystemRoot")+`\a.exe` {
		t.Errorf("listed reads as %+v", e)
	}
}

func TestANameIsLookedUpInPackagesAlone(t *testing.T) {
	for name, want := range map[string]string{"Slack": "Slack", `@shell32.dll,-1`: `@shell32.dll,-1`, "ms-resource:Nothing": "", "@{gone?ms-resource://gone/a}": ""} {
		if got := lookedUp(name, "Gone_1.0_x64__abc"); got != want {
			t.Errorf("%s is %q, want %q", name, got, want)
		}
	}
}
