package api

import (
	"fmt"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/platform"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

func TestADesktopRunSaysTheStorageLocationIsNotThere(t *testing.T) {
	err := fmt.Errorf("prepare home: %w", ErrBackupPathNotMounted)
	desktop := &Service{}
	desktop.SetPlatform(platform.Desktop{})
	if got := desktop.runErrText(err); got != store.ReasonRepoGoneDesktop {
		t.Errorf("desktop run error = %q, want %q", got, store.ReasonRepoGoneDesktop)
	}
	if got := (&Service{}).runErrText(err); !strings.Contains(got, "mount late at boot") {
		t.Errorf("server run error = %q, want the server's own sentence", got)
	}
}
