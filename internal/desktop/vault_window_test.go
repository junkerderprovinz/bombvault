package desktop

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/vault"
)

func TestTheWindowOpensForAnAdministratorAndClosesOnRequest(t *testing.T) {
	dir := t.TempDir()
	h, err := vault.Handler(dir)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()

	run := func(ctx context.Context, done string) error {
		return vault.HoldWindow(ctx, dir, done, time.Minute)
	}
	closeWindow, err := openWindow(context.Background(), srv.URL, run)
	if err != nil {
		t.Fatalf("openWindow = %v", err)
	}
	if !windowAnswers(context.Background(), srv.URL) {
		t.Error("the service does not report the window as open")
	}
	closeWindow()
	if windowAnswers(context.Background(), srv.URL) {
		t.Error("the window is still open after closing")
	}
}

func TestADeclinedPromptEndsTheWait(t *testing.T) {
	srv := httptest.NewServer(nil)
	defer srv.Close()
	run := func(context.Context, string) error { return api.ErrVaultRefused }
	if _, err := openWindow(context.Background(), srv.URL, run); !errors.Is(err, api.ErrVaultRefused) {
		t.Fatalf("openWindow with a declined prompt = %v, want the refusal", err)
	}
}
