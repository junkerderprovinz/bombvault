package api

import (
	"context"
	"errors"
	"net/http"
	"testing"
)

type windowVault struct {
	fakeVault
	opened, closed int
	openErr        error
	reason         string
	order          *[]string
}

func (w *windowVault) StopReason(context.Context) string { return w.reason }

func (w *windowVault) OpenWindow(context.Context) (func(), error) {
	if w.openErr != nil {
		return nil, w.openErr
	}
	w.opened++
	*w.order = append(*w.order, "open")
	return func() { w.closed++; *w.order = append(*w.order, "close") }, nil
}

func setFilesPath(t *testing.T, f *placementFixture, path string) {
	t.Helper()
	settings, err := f.st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	settings.FilesPath = path
	if err := f.st.UpdateSettings(settings); err != nil {
		t.Fatal(err)
	}
}

func protectedSettings(t *testing.T, f *placementFixture) {
	t.Helper()
	setFilesPath(t, f, "rest:http://127.0.0.1:24731/files")
}

func TestTheStateSaysWhyAStoppedVaultStopped(t *testing.T) {
	f := newPlacementFixture(t)
	order := []string{}
	v := &windowVault{fakeVault: fakeVault{state: VaultMissing}, reason: "the port is taken", order: &order}
	f.svc.SetVaultSetup(v)
	if res := f.do(http.MethodGet, "/api/desktop/vault", nil); res["reason"] != "the port is taken" {
		t.Errorf("state of a stopped vault = %v, want its reason", res)
	}
	v.state = VaultReady
	if res := f.do(http.MethodGet, "/api/desktop/vault", nil); res["reason"] != nil && res["reason"] != "" {
		t.Errorf("state of a running vault = %v, want no reason", res)
	}
}

func TestFreeingSpaceOpensTheWindowOnlyAroundThePrune(t *testing.T) {
	f := newPlacementFixture(t)
	protectedSettings(t, f)
	order := []string{}
	v := &windowVault{fakeVault: fakeVault{state: VaultReady}, order: &order}
	f.svc.SetVaultSetup(v)
	sizes := []int64{900, 400}
	f.svc.vaultFree = vaultFreeHooks{
		size: func(context.Context) (int64, error) { n := sizes[0]; sizes = sizes[1:]; return n, nil },
		prune: func(context.Context) error {
			if !f.svc.vaultWindowOpen.Load() {
				t.Error("the prune ran without the window flag")
			}
			order = append(order, "prune")
			return nil
		},
	}
	freed, err := f.svc.FreeVaultSpace(context.Background())
	if err != nil || freed != 500 {
		t.Fatalf("FreeVaultSpace = %d, %v, want 500", freed, err)
	}
	if got := order; len(got) != 3 || got[0] != "open" || got[1] != "prune" || got[2] != "close" {
		t.Errorf("order = %v, want open, prune, close", got)
	}
	if f.svc.vaultWindowOpen.Load() {
		t.Error("the window flag stayed set")
	}
}

func TestFreeingSpaceClosesTheWindowWhenThePruneFails(t *testing.T) {
	f := newPlacementFixture(t)
	protectedSettings(t, f)
	order := []string{}
	v := &windowVault{fakeVault: fakeVault{state: VaultReady}, order: &order}
	f.svc.SetVaultSetup(v)
	f.svc.vaultFree = vaultFreeHooks{
		size:  func(context.Context) (int64, error) { return 10, nil },
		prune: func(context.Context) error { return errors.New("restic failed") },
	}
	if _, err := f.svc.FreeVaultSpace(context.Background()); err == nil {
		t.Fatal("a failed prune reported success")
	}
	if v.closed != 1 || f.svc.vaultWindowOpen.Load() {
		t.Errorf("window closed %d times, flag %v, want closed once and the flag cleared", v.closed, f.svc.vaultWindowOpen.Load())
	}
}

func TestFreeingSpaceIsRefusedWhileProtectionIsOff(t *testing.T) {
	f := newPlacementFixture(t)
	setFilesPath(t, f, "/backups/files")
	order := []string{}
	v := &windowVault{fakeVault: fakeVault{state: VaultReady}, order: &order}
	f.svc.SetVaultSetup(v)
	f.svc.vaultFree = vaultFreeHooks{
		size:  func(context.Context) (int64, error) { return 1, nil },
		prune: func(context.Context) error { t.Error("pruned with protection off"); return nil },
	}
	if _, err := f.svc.FreeVaultSpace(context.Background()); err == nil {
		t.Fatal("freeing space with protection off was allowed")
	}
	if v.opened != 0 {
		t.Error("a window was opened with protection off")
	}
	if res := f.do(http.MethodPost, "/api/desktop/vault/free", nil); res["ok"] != false {
		t.Errorf("the route with protection off = %v, want an error", res)
	}
}

func TestFreeingSpaceNeedsTheServiceToRun(t *testing.T) {
	f := newPlacementFixture(t)
	protectedSettings(t, f)
	order := []string{}
	for _, st := range []VaultState{VaultMissing, VaultOccupied} {
		v := &windowVault{fakeVault: fakeVault{state: st}, order: &order}
		f.svc.SetVaultSetup(v)
		if _, err := f.svc.FreeVaultSpace(context.Background()); err == nil || v.opened != 0 {
			t.Errorf("state %s: err %v, windows %d, want a refusal without a window", st, err, v.opened)
		}
	}
}

func TestADeclinedPromptLeavesTheVaultAlone(t *testing.T) {
	f := newPlacementFixture(t)
	protectedSettings(t, f)
	order := []string{}
	v := &windowVault{fakeVault: fakeVault{state: VaultReady}, openErr: ErrVaultRefused, order: &order}
	f.svc.SetVaultSetup(v)
	f.svc.vaultFree = vaultFreeHooks{
		size:  func(context.Context) (int64, error) { return 1, nil },
		prune: func(context.Context) error { t.Error("pruned without a window"); return nil },
	}
	res := f.do(http.MethodPost, "/api/desktop/vault/free", nil)
	if res["ok"] != false || res["reason"] != "refused" {
		t.Errorf("a declined prompt = %v, want refused", res)
	}
}

func TestOnlyTheVaultsOwnRepositoryCountsAsOpen(t *testing.T) {
	f := newPlacementFixture(t)
	order := []string{}
	f.svc.SetVaultSetup(&windowVault{fakeVault: fakeVault{state: VaultReady}, order: &order})
	f.svc.vaultWindowOpen.Store(true)
	if !f.svc.vaultWindowCovers("rest:http://127.0.0.1:24731/files") {
		t.Error("the vault's repository is not covered by an open window")
	}
	if f.svc.vaultWindowCovers("rest:http://nas:8000/files") {
		t.Error("another server's repository is covered by the window")
	}
	f.svc.vaultWindowOpen.Store(false)
	if f.svc.vaultWindowCovers("rest:http://127.0.0.1:24731/files") {
		t.Error("a closed window covers the vault")
	}
}
