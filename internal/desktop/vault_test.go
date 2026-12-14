package desktop

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/vault"
)

func TestTheVaultIsReadyWhileItAnswers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	v := vaultSetup{address: srv.URL, dir: t.TempDir(), owner: func() error { return nil }}
	if got := v.VaultState(context.Background()); got != api.VaultReady {
		t.Errorf("state with a server that answers = %s, want ready", got)
	}
	srv.Close()
	if got := v.VaultState(context.Background()); got != api.VaultMissing {
		t.Errorf("state without a server = %s, want missing", got)
	}
}

func TestTheVaultTestNamesAnOpenFolder(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(vault.Canary(dir), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	v := vaultSetup{dir: dir}
	verdict, err := v.TestVault(context.Background())
	if err != nil || verdict.Protected || verdict.Detail == "" {
		t.Fatalf("TestVault of a folder anybody may delete in = %+v, %v, want unprotected with a reason", verdict, err)
	}
}

func TestTheVaultTestFindsNothingToTestWithoutTheFile(t *testing.T) {
	if _, err := (vaultSetup{dir: t.TempDir()}).TestVault(context.Background()); err == nil {
		t.Fatal("a folder without the test file proves nothing")
	}
}

func TestTheVaultIsOccupiedWhenAnotherProgramListens(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer srv.Close()
	v := vaultSetup{address: srv.URL, dir: t.TempDir(), owner: func() error { return errors.New("not the service") }}
	if got := v.VaultState(context.Background()); got != api.VaultOccupied {
		t.Errorf("state with a squatter that answers like the vault = %s, want occupied", got)
	}
}

func TestTheVaultIsMissingWhenNobodyListens(t *testing.T) {
	v := vaultSetup{address: "http://127.0.0.1:1", dir: t.TempDir(), owner: func() error { return vault.ErrNotListening }}
	if got := v.VaultState(context.Background()); got != api.VaultMissing {
		t.Errorf("state with no listener = %s, want missing", got)
	}
}
