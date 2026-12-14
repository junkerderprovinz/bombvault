package api

import (
	"context"
	"errors"
	"github.com/junkerderprovinz/bombvault/internal/store"
	"net/http"
	"runtime"
	"strings"
)

// VaultState is how the protected folder of the desktop app stands on this
// computer.
type VaultState string

const (
	VaultReady   VaultState = "ready"
	VaultMissing VaultState = "missing"
	// VaultOccupied means another program listens on the service's port, which
	// BombVault does not hand a backup to.
	VaultOccupied    VaultState = "occupied"
	VaultUnsupported VaultState = "unsupported"
)

// ErrVaultRefused means the person turned the administrator prompt down.
var ErrVaultRefused = errors.New("the administrator prompt was turned down, so the protected folder stays off")

var (
	errVaultOccupied = errors.New("another program is using the port of the protected folder, so BombVault does not hand it a backup")
	errVaultDown     = errors.New("the protected folder is not running, so this backup waits until it is turned on again")
)

// refuseVaultNotReady refuses a backup into the protected folder unless its
// service is the one answering.
func (s *Service) refuseVaultNotReady(settings store.Settings, domain string) error {
	v := s.vaultSetup()
	if v == nil || !strings.HasPrefix(domainPathRaw(domain, settings), "rest:"+v.VaultAddress()) {
		return nil
	}
	switch v.VaultState(context.Background()) {
	case VaultOccupied:
		return errVaultOccupied
	case VaultMissing:
		return errVaultDown
	}
	return nil
}

// VaultVerdict is what the delete test found. Protected is true when the
// delete was refused.
type VaultVerdict struct {
	Protected bool
	Detail    string
}

// VaultSetup is the protected folder of the desktop app: a service that owns
// the folder, which setup installs after asking for administrator rights once.
type VaultSetup interface {
	VaultState(ctx context.Context) VaultState
	VaultAddress() string
	InstallVault(ctx context.Context) error
	// TestVault tries to delete a file in the folder as the person signed in.
	// An error means the test proved nothing.
	TestVault(ctx context.Context) (VaultVerdict, error)
}

// SetVaultSetup gives the service what sets up the protected folder on this
// computer.
func (s *Service) SetVaultSetup(v VaultSetup) {
	s.vaultMu.Lock()
	defer s.vaultMu.Unlock()
	s.vault = v
}

func (s *Service) vaultSetup() VaultSetup {
	s.vaultMu.Lock()
	defer s.vaultMu.Unlock()
	return s.vault
}

func (h *Handler) registerVaultRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/desktop/vault", h.handleVaultState)
	mux.HandleFunc("POST /api/desktop/vault/install", h.handleInstallVault)
	mux.HandleFunc("POST /api/desktop/vault/test", h.handleTestVault)
}

func (h *Handler) handleVaultState(w http.ResponseWriter, r *http.Request) {
	v := h.svc.vaultSetup()
	if v == nil {
		writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"state": VaultUnsupported, "os": runtime.GOOS}))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"state": v.VaultState(r.Context()), "address": v.VaultAddress(), "os": runtime.GOOS}))
}

func (h *Handler) handleInstallVault(w http.ResponseWriter, r *http.Request) {
	v := h.svc.vaultSetup()
	fail := func(reason string, err error) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "reason": reason, "error": err.Error()})
	}
	if v == nil {
		fail("unsupported", errors.New("this computer has no protected folder to set up"))
		return
	}
	if v.VaultState(r.Context()) == VaultOccupied {
		fail("occupied", errVaultOccupied)
		return
	}
	if v.VaultState(r.Context()) != VaultReady {
		if err := v.InstallVault(r.Context()); err != nil {
			if errors.Is(err, ErrVaultRefused) {
				fail("refused", err)
			} else {
				fail("failed", err)
			}
			return
		}
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"state": v.VaultState(r.Context()), "address": v.VaultAddress()}))
}

func (h *Handler) handleTestVault(w http.ResponseWriter, r *http.Request) {
	v := h.svc.vaultSetup()
	if v == nil || v.VaultState(r.Context()) != VaultReady {
		writeJSON(w, http.StatusOK, failEnvelope(errors.New("the protected folder is not set up, so there is nothing to test")))
		return
	}
	verdict, err := v.TestVault(r.Context())
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"protected": verdict.Protected, "detail": verdict.Detail}))
}
