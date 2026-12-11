package desktop

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/api"
	"github.com/junkerderprovinz/bombvault/internal/imager"
)

func TestInstallImagerNamesAHelperTheAppLacks(t *testing.T) {
	var out bytes.Buffer
	missing := filepath.Join(t.TempDir(), "bombvault-imager")
	if code := installImager(Tools{Imager: missing, Restic: missing}, &out); code != 1 {
		t.Fatalf("code = %d", code)
	}
	if !strings.Contains(out.String(), "missing bombvault-imager") {
		t.Fatalf("out = %q", out.String())
	}
}

func TestTheAppTellsATurnedDownPromptFromAFailedSetup(t *testing.T) {
	refused := imagerSetup{install: func(context.Context, imager.From) error {
		return fmt.Errorf("set up: %w", imager.ErrRefused)
	}}
	if err := refused.InstallImager(context.Background()); !errors.Is(err, api.ErrImagerRefused) {
		t.Fatalf("a turned down prompt: %v", err)
	}
	failed := imagerSetup{install: func(context.Context, imager.From) error { return errors.New("disk full") }}
	if err := failed.InstallImager(context.Background()); err == nil || errors.Is(err, api.ErrImagerRefused) {
		t.Fatalf("a failed setup: %v", err)
	}
}
