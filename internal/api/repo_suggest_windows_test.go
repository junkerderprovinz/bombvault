package api

import (
	"errors"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/paths"
)

func TestTheSuggestionForAWindowsDrivePathIsAccepted(t *testing.T) {
	err := repoPathError("/", "/C:/Users/x/repo", paths.ErrAbsoluteSub)
	var refusal *repoPathErr
	if !errors.As(err, &refusal) {
		t.Fatalf("repoPathError = %v", err)
	}
	if refusal.suggest != "C/Users/x/repo" {
		t.Errorf("suggestion = %q, want C/Users/x/repo", refusal.suggest)
	}
	if strings.Contains(err.Error(), "host") {
		t.Errorf("a location on this computer is refused in the words of a server: %v", err)
	}
	if err := staticNamedRepoRefusals(refusal.suggest, "/", "/"); err != nil {
		t.Errorf("the suggestion %q is refused: %v", refusal.suggest, err)
	}
}
