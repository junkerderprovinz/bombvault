package autorun

import (
	"errors"
	"fmt"
	"os"
	"testing"

	"golang.org/x/sys/windows/registry"
)

func TestRemovingEverywhereTakesBombVaultOutOfEverySignedInUser(t *testing.T) {
	Key = fmt.Sprintf(`Software\BombVault test run %d`, os.Getpid())
	t.Cleanup(func() { _ = registry.DeleteKey(registry.CURRENT_USER, Key) })
	k, _, err := registry.CreateKey(registry.CURRENT_USER, Key, registry.SET_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{Value, "Other"} {
		if err := k.SetStringValue(name, `C:\x.exe`); err != nil {
			t.Fatal(err)
		}
	}
	_ = k.Close()

	if err := RemoveEverywhere(); err != nil {
		t.Fatal(err)
	}
	k, err = registry.OpenKey(registry.CURRENT_USER, Key, registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close() //nolint:errcheck // read-only
	if _, _, err := k.GetStringValue(Value); !errors.Is(err, registry.ErrNotExist) {
		t.Errorf("BombVault's entry is still there: %v", err)
	}
	if _, _, err := k.GetStringValue("Other"); err != nil {
		t.Errorf("another program's entry went too: %v", err)
	}
	if err := RemoveEverywhere(); err != nil {
		t.Fatalf("removing with nothing left: %v", err)
	}
}
