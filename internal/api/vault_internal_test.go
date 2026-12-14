package api

import (
	"context"
	"errors"
	"github.com/junkerderprovinz/bombvault/internal/store"
	"net/http"
	"testing"
)

type fakeVault struct {
	state    VaultState
	installs int
	err      error
	verdict  VaultVerdict
	testErr  error
}

func (f *fakeVault) VaultState(context.Context) VaultState { return f.state }
func (f *fakeVault) VaultAddress() string                  { return "http://127.0.0.1:24731" }

func (f *fakeVault) InstallVault(context.Context) error {
	f.installs++
	if f.err == nil {
		f.state = VaultReady
	}
	return f.err
}

func (f *fakeVault) TestVault(context.Context) (VaultVerdict, error) { return f.verdict, f.testErr }

func TestTheVaultStateFollowsItsSetup(t *testing.T) {
	f := newPlacementFixture(t)
	if res := f.do(http.MethodGet, "/api/desktop/vault", nil); res["state"] != string(VaultUnsupported) {
		t.Errorf("without a setup = %v, want unsupported", res)
	}
	f.svc.SetVaultSetup(&fakeVault{state: VaultMissing})
	res := f.do(http.MethodGet, "/api/desktop/vault", nil)
	if res["state"] != string(VaultMissing) || res["address"] != "http://127.0.0.1:24731" {
		t.Errorf("with a setup = %v, want its state and address", res)
	}
}

func TestInstallingTheVaultSaysWhetherItWorked(t *testing.T) {
	f := newPlacementFixture(t)
	for _, c := range []struct {
		setup  *fakeVault
		ok     bool
		reason string
	}{
		{&fakeVault{state: VaultMissing}, true, ""},
		{&fakeVault{state: VaultReady}, true, ""},
		{&fakeVault{state: VaultMissing, err: ErrVaultRefused}, false, "refused"},
		{&fakeVault{state: VaultMissing, err: errors.New("the service did not start")}, false, "failed"},
	} {
		wasReady := c.setup.state == VaultReady
		f.svc.SetVaultSetup(c.setup)
		res := f.do(http.MethodPost, "/api/desktop/vault/install", nil)
		if res["ok"] != c.ok || (c.reason != "" && res["reason"] != c.reason) {
			t.Errorf("install from %s with %v = %v", c.setup.state, c.setup.err, res)
		}
		if c.ok && res["state"] != string(VaultReady) {
			t.Errorf("after an install = %v, want ready", res)
		}
		if wasReady && c.setup.installs != 0 {
			t.Error("a vault that runs was sent to the administrator prompt again")
		}
	}
}

func TestTheVaultTestReportsTheVerdict(t *testing.T) {
	f := newPlacementFixture(t)
	f.svc.SetVaultSetup(&fakeVault{state: VaultReady, verdict: VaultVerdict{Protected: true, Detail: "refused"}})
	if res := f.do(http.MethodPost, "/api/desktop/vault/test", nil); res["ok"] != true || res["protected"] != true {
		t.Errorf("a refused delete = %v, want protected", res)
	}
	f.svc.SetVaultSetup(&fakeVault{state: VaultReady, verdict: VaultVerdict{Detail: "the folder let the delete through"}})
	if res := f.do(http.MethodPost, "/api/desktop/vault/test", nil); res["ok"] != true || res["protected"] != false {
		t.Errorf("an accepted delete = %v, want not protected", res)
	}
	f.svc.SetVaultSetup(&fakeVault{state: VaultReady, testErr: errors.New("the service is not running")})
	if res := f.do(http.MethodPost, "/api/desktop/vault/test", nil); res["ok"] != false {
		t.Errorf("an inconclusive test = %v, want an error and no verdict", res)
	}
	f.svc.SetVaultSetup(&fakeVault{state: VaultMissing})
	if res := f.do(http.MethodPost, "/api/desktop/vault/test", nil); res["ok"] != false {
		t.Errorf("a test without the vault = %v, want an error", res)
	}
}

func TestABackupIntoTheVaultIsRefusedWhileAnotherProgramHoldsItsPort(t *testing.T) {
	f := newPlacementFixture(t)
	into := store.Settings{FilesPath: "rest:http://127.0.0.1:24731/files"}
	elsewhere := store.Settings{FilesPath: "rest:http://nas:8000/files"}

	f.svc.SetVaultSetup(&fakeVault{state: VaultOccupied})
	if err := f.svc.refuseOwnFolderOff(into, "files"); !errors.Is(err, errVaultOccupied) {
		t.Errorf("a backup into the vault while its port is held = %v, want %v", err, errVaultOccupied)
	}
	if err := f.svc.refuseOwnFolderOff(elsewhere, "files"); err != nil {
		t.Errorf("a backup to another server was refused over the vault: %v", err)
	}

	f.svc.SetVaultSetup(&fakeVault{state: VaultMissing})
	if err := f.svc.refuseOwnFolderOff(into, "files"); !errors.Is(err, errVaultDown) {
		t.Errorf("a backup into a vault that does not run = %v, want %v", err, errVaultDown)
	}

	f.svc.SetVaultSetup(&fakeVault{state: VaultReady})
	if err := f.svc.refuseOwnFolderOff(into, "files"); err != nil {
		t.Errorf("a backup into a vault that runs was refused: %v", err)
	}
}

func TestAnOccupiedVaultPortIsNeitherInstalledOverNorTested(t *testing.T) {
	f := newPlacementFixture(t)
	setup := &fakeVault{state: VaultOccupied}
	f.svc.SetVaultSetup(setup)
	if res := f.do(http.MethodPost, "/api/desktop/vault/install", nil); res["ok"] != false || res["reason"] != "occupied" {
		t.Errorf("install over an occupied port = %v, want refused as occupied", res)
	}
	if res := f.do(http.MethodPost, "/api/desktop/vault/test", nil); res["ok"] != false {
		t.Errorf("a test through an occupied port = %v, want no verdict", res)
	}
	if setup.installs != 0 {
		t.Error("the service was installed while another program held its port")
	}
}

func (f *fakeVault) StopReason(context.Context) string { return "" }

func (f *fakeVault) OpenWindow(context.Context) (func(), error) { return func() {}, nil }
