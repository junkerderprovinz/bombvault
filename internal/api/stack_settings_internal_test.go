package api

import (
	"encoding/json"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

func TestTheStackSwitchesTravelWithTheSettingsFile(t *testing.T) {
	src, srcStore := newPortableHandler(t, appKeyA)
	seedSource(t, src, srcStore)
	if _, err := srcStore.MutateSettings(func(s *store.Settings) error {
		s.StacksTogether, s.IncludeNewContainers = true, true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	body, _ := doExport(t, src, "")

	var older map[string]any
	if err := json.Unmarshal(body, &older); err != nil {
		t.Fatal(err)
	}
	settings := older["settings"].(map[string]any)
	delete(settings, "stacksTogether")
	delete(settings, "includeNewContainers")
	withoutThem, err := json.Marshal(older)
	if err != nil {
		t.Fatal(err)
	}

	dst, dstStore := newPortableHandler(t, appKeyB)
	for _, file := range [][]byte{body, withoutThem} {
		if env := doImport(t, dst, file, "?apply=true"); env["ok"] != true {
			t.Fatalf("import = %v", env)
		}
		s, err := dstStore.GetSettings()
		if err != nil || !s.StacksTogether || !s.IncludeNewContainers {
			t.Fatalf("stacks together = %v, new containers = %v, %v", s.StacksTogether, s.IncludeNewContainers, err)
		}
	}
}
