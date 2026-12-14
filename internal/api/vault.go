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

var errVaultOff = errors.New("protection is off, so there is nothing to free up")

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
	// StopReason is the last error the service reported, empty when there is
	// none or it cannot be read.
	StopReason(ctx context.Context) string
	// OpenWindow asks for administrator rights and lets deletes through until
	// the returned function is called.
	OpenWindow(ctx context.Context) (func(), error)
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
	mux.HandleFunc("POST /api/desktop/vault/free", h.handleFreeVault)
}

func (h *Handler) handleVaultState(w http.ResponseWriter, r *http.Request) {
	v := h.svc.vaultSetup()
	if v == nil {
		writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"state": VaultUnsupported, "os": runtime.GOOS}))
		return
	}
	state := v.VaultState(r.Context())
	body := map[string]any{"state": state, "address": v.VaultAddress(), "os": runtime.GOOS}
	if state == VaultMissing {
		if reason := v.StopReason(r.Context()); reason != "" {
			body["reason"] = reason
		}
	}
	writeJSON(w, http.StatusOK, okEnvelope(body))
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

// vaultFreeHooks stand in for the repository size and the prune, which need a
// real restic.
type vaultFreeHooks struct {
	size  func(ctx context.Context) (int64, error)
	prune func(ctx context.Context) error
}

// vaultWindowCovers reports whether repo is the protected folder's, which may
// be pruned while its window is open.
func (s *Service) vaultWindowCovers(repo string) bool {
	if !s.vaultWindowOpen.Load() {
		return false
	}
	v := s.vaultSetup()
	return v != nil && strings.HasPrefix(repo, "rest:"+v.VaultAddress())
}

// FreeVaultSpace applies the retention rules to the protected folder and
// returns the bytes that gave back. The service refuses deletes, so an
// administrator opens a window for the prune and closes it again.
func (s *Service) FreeVaultSpace(ctx context.Context) (int64, error) {
	v := s.vaultSetup()
	if v == nil {
		return 0, errors.New("this computer has no protected folder")
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		return 0, err
	}
	if !strings.HasPrefix(domainPathRaw("files", settings), "rest:"+v.VaultAddress()) {
		return 0, errVaultOff
	}
	switch v.VaultState(ctx) {
	case VaultOccupied:
		return 0, errVaultOccupied
	case VaultMissing:
		return 0, errVaultDown
	}
	size, prune := s.vaultFree.size, s.vaultFree.prune
	if size == nil {
		size = func(ctx context.Context) (int64, error) { return s.vaultRepoSize(ctx, v) }
	}
	if prune == nil {
		prune = func(ctx context.Context) error {
			_, err := s.PruneDomain(ctx, "files", "local")
			return err
		}
	}
	before, err := size(ctx)
	if err != nil {
		return 0, err
	}
	closeWindow, err := v.OpenWindow(ctx)
	if err != nil {
		return 0, err
	}
	s.vaultWindowOpen.Store(true)
	pruneErr := prune(ctx)
	s.vaultWindowOpen.Store(false)
	closeWindow()
	if pruneErr != nil {
		return 0, pruneErr
	}
	after, err := size(ctx)
	if err != nil {
		return 0, err
	}
	return max(before-after, 0), nil
}

func (s *Service) vaultRepoSize(ctx context.Context, v VaultSetup) (int64, error) {
	settings, repos, _, err := s.domainReposForOp("files", "local")
	if err != nil {
		return 0, err
	}
	for _, r := range repos {
		if !strings.HasPrefix(r.Loc, "rest:"+v.VaultAddress()) {
			continue
		}
		res, err := s.engine.Stats(ctx, r.Loc, "raw-data", s.repoModeFor(settings, "files", "local", r.Loc))
		return res.TotalSize, err
	}
	return 0, errVaultOff
}

func (h *Handler) handleFreeVault(w http.ResponseWriter, r *http.Request) {
	freed, err := h.svc.FreeVaultSpace(r.Context())
	if err != nil {
		reason := "failed"
		if errors.Is(err, ErrVaultRefused) {
			reason = "refused"
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "reason": reason, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"freed": freed}))
}
