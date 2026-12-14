package desktop

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/vault"
)

// vaultSetup is the protected folder as the interface sees it. Whether it is
// there depends on the service answering, so a service that was stopped or
// removed shows as missing.
type vaultSetup struct {
	address string
	dir     string
	// owner says whether the service holds the port.
	owner   func() error
	install func(ctx context.Context) error
}

func newVaultSetup(install func(ctx context.Context) error) vaultSetup {
	return vaultSetup{
		address: vault.Address(),
		dir:     vault.Dir(),
		owner:   func() error { return vault.CheckOwner(vault.Port) },
		install: install,
	}
}

func (v vaultSetup) VaultAddress() string { return v.address }

func (v vaultSetup) VaultState(ctx context.Context) api.VaultState {
	if err := v.owner(); err != nil {
		if errors.Is(err, vault.ErrNotListening) {
			return api.VaultMissing
		}
		return api.VaultOccupied
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.address+"/healthz", nil)
	if err != nil {
		return api.VaultMissing
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return api.VaultMissing
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		return api.VaultMissing
	}
	return api.VaultReady
}

func (v vaultSetup) InstallVault(ctx context.Context) error { return v.install(ctx) }

// TestVault tries to delete the service's test file as the person signed in.
func (v vaultSetup) TestVault(context.Context) (api.VaultVerdict, error) {
	protected, err := vault.RemoveProbe(vault.Canary(v.dir))
	if err != nil {
		return api.VaultVerdict{}, err
	}
	if !protected {
		return api.VaultVerdict{Detail: "the folder let the test file be deleted"}, nil
	}
	return api.VaultVerdict{Protected: true, Detail: "the delete was refused"}, nil
}
