package api

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/config"
)

func TestAnExpiredSignInIsNotTakenForABackendWithoutAbout(t *testing.T) {
	stderr := "2026/10/22 10:00:00 CRITICAL: Failed to about: about call failed: couldn't get about: oauth2: \"invalid_grant\"\n"

	err := aboutFailure(stderr, errors.New("exit status 1"))

	if errors.Is(err, errAboutUnsupported) {
		t.Fatal("a failed sign-in was filed as a backend that cannot tell its free space")
	}
	if !strings.Contains(err.Error(), "invalid_grant") {
		t.Fatalf("err = %v, want rclone's reason", err)
	}
}

func TestABackendWithoutAboutIsSaidToBeUnmeasurable(t *testing.T) {
	stderr := "2026/10/22 10:00:00 CRITICAL: Failed to about: sftp root '' doesn't support about\n"

	if err := aboutFailure(stderr, errors.New("exit status 1")); !errors.Is(err, errAboutUnsupported) {
		t.Fatalf("err = %v, want the backend named as unmeasurable", err)
	}
}

func TestRcloneAboutStartsTheConfiguredProgram(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "librclone.so")

	_, err := rcloneAbout(context.Background(), missing, "", "box:bv")

	if err == nil || !strings.Contains(err.Error(), "librclone.so") {
		t.Fatalf("err = %v, want the failure of starting %s", err, missing)
	}
}

func TestTheServiceRunsRcloneFromTheConfiguredPath(t *testing.T) {
	s := &Service{cfg: config.Config{RcloneBinary: "/lib/librclone.so"}}
	if got := s.remotes().Bin; got != "/lib/librclone.so" {
		t.Fatalf("Bin = %q, want the configured rclone", got)
	}
}
