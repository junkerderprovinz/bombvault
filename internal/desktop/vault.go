package desktop

import (
	"context"
	"errors"
	"net/http"
	"os"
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
	// runWindow runs as an administrator until the file it is given appears.
	runWindow func(ctx context.Context, done string) error
	// reason is the last error the service reported, if it can be read.
	reason func(ctx context.Context) string
}

func newVaultSetup(install func(ctx context.Context) error, runWindow func(ctx context.Context, done string) error, reason func(ctx context.Context) string) vaultSetup {
	return vaultSetup{
		address:   vault.Address(),
		dir:       vault.Dir(),
		owner:     func() error { return vault.CheckOwner(vault.Port) },
		install:   install,
		runWindow: runWindow,
		reason:    reason,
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

func (v vaultSetup) StopReason(ctx context.Context) string {
	if v.reason == nil {
		return ""
	}
	return v.reason(ctx)
}

// OpenWindow asks for administrator rights and lets deletes through until the
// returned function is called.
func (v vaultSetup) OpenWindow(ctx context.Context) (func(), error) {
	return openWindow(ctx, v.address, v.runWindow)
}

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

// windowWait is how long opening a window waits, which covers the person
// reading the administrator prompt.
const windowWait = 3 * time.Minute

// windowAnswers reports whether the service at address says a window is open.
func windowAnswers(ctx context.Context, address string) bool {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address+"/healthz", nil)
	if err != nil {
		return false
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.Header.Get(vault.WindowHeader) == "open"
}

// openWindow starts run as an administrator, which holds a window open until
// the file it is given appears, and returns once the service reports the
// window. The function it returns closes the window and waits for run to end.
func openWindow(ctx context.Context, address string, run func(ctx context.Context, done string) error) (func(), error) {
	f, err := os.CreateTemp("", "bombvault-window-*")
	if err != nil {
		return nil, err
	}
	done := f.Name()
	_ = f.Close()
	_ = os.Remove(done)

	runCtx, cancel := context.WithCancel(ctx)
	ended := make(chan error, 1)
	go func() { ended <- run(runCtx, done) }()
	closeWindow := func() {
		_ = os.WriteFile(done, nil, 0o600)
		select {
		case <-ended: //nolint:errcheck // the elevated process ended, whatever it said
		case <-time.After(30 * time.Second):
		}
		cancel()
		_ = os.Remove(done)
	}

	deadline := time.After(windowWait)
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case err := <-ended:
			cancel()
			if err == nil {
				err = errors.New("the window closed before it was used")
			}
			return nil, err
		case <-deadline:
			closeWindow()
			return nil, errors.New("the protected folder did not open for maintenance in time")
		case <-ctx.Done():
			closeWindow()
			return nil, ctx.Err()
		case <-tick.C:
			if windowAnswers(ctx, address) {
				return closeWindow, nil
			}
		}
	}
}
