package api_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/model"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

func TestContainerRestoreKeepsTheCheckpointOfAVMWithTheSameName(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{
		AppKey:            strings.Repeat("a", 64),
		DataDir:           dir,
		HostMountRoot:     "/host/user",
		FlashTemplatesDir: dir + "/flash",
	}
	st := newMemStore(t)
	s := mustSettings(t, st)
	s.EncryptionEnabled = false
	s.ContainersPath = "rest:http://127.0.0.1/containers"
	if err := st.UpdateSettings(s); err != nil {
		t.Fatal(err)
	}
	defBytes, err := marshalDefinition(model.Inspect{
		Name:   "/homeassistant",
		Config: model.Config{Image: "homeassistant:latest"},
	}, "<xml/>")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertTarget(store.Target{
		ContainerName: "homeassistant",
		AppdataPaths:  []string{"/host/user/user/appdata/homeassistant"},
		Definition:    string(defBytes),
	}); err != nil {
		t.Fatal(err)
	}
	vm, err := st.UpsertVMTarget(store.VMTarget{Name: "homeassistant", Method: "graceful"})
	if err != nil {
		t.Fatal(err)
	}
	kept := filepath.Join(dir, "vm-checkpoints", vm.ID+".xml")
	if err := os.MkdirAll(filepath.Dir(kept), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(kept, []byte("<domaincheckpoint/>"), 0o600); err != nil {
		t.Fatal(err)
	}
	eng := &fakeResticEngine{snaps: []restic.Snapshot{{
		ID:    "aaaa1111",
		Tags:  []string{"container:homeassistant"},
		Paths: []string{"/host/user/user/appdata/homeassistant"},
	}}}
	svc := api.NewService(cfg, st, &fakeServiceDocker{}, fakeVirsh{}, eng)

	if err := svc.Restore(context.Background(), "homeassistant", "aaaa1111", true, "", false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(kept); err != nil {
		t.Fatalf("the VM's kept checkpoint is gone: %v", err)
	}
}
