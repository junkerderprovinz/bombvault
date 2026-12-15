package api

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/restic"
)

func TestFailEnvelopeNamesTheKindOfAKnownFailure(t *testing.T) {
	env := failEnvelope(fmt.Errorf("check: %w", restic.ErrRepoLocked))
	if env["errorCode"] != "repo-locked" {
		t.Errorf("errorCode = %v, want repo-locked", env["errorCode"])
	}
	if env["ok"] != false || env["error"] == "" {
		t.Errorf("envelope lost its raw message: %v", env)
	}
}

func TestFailEnvelopeLeavesAnUnknownFailureUncoded(t *testing.T) {
	env := failEnvelope(errors.New("something nobody has seen"))
	if _, ok := env["errorCode"]; ok {
		t.Errorf("unknown failure got a code: %v", env["errorCode"])
	}
}

func TestFailureCodeOnlyForFailedRuns(t *testing.T) {
	if got := failureCode("failed", "no space left on device"); got != "disk-full" {
		t.Errorf("failed run: %q", got)
	}
	if got := failureCode("success", "no space left on device"); got != "" {
		t.Errorf("successful run with a note: %q", got)
	}
}

func TestExplainFailureLeadsWithTheMeaning(t *testing.T) {
	got := explainFailure(fmt.Errorf("restic backup: %w", restic.ErrWrongPassword))
	if !strings.HasPrefix(got, "The storage location does not accept the saved password.") {
		t.Errorf("explanation does not come first: %q", got)
	}
	if !strings.Contains(got, " Details: ") {
		t.Errorf("raw text missing: %q", got)
	}
	if got := explainFailure(errors.New("boom")); got != "boom" {
		t.Errorf("unknown error changed: %q", got)
	}
}
