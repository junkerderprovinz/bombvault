package api

import (
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/keydeposit"
	"github.com/junkerderprovinz/bombvault/internal/platform"
)

func TestANodeOnAComputerRefusesToKeepItsBackups(t *testing.T) {
	n, d := keepingNode(t)
	n.node.svc.SetPlatform(platform.Desktop{})
	w := n.call(t, keydeposit.ProofNodeKeep, nodeKeepPath, nodeKeepCall{Address: "https://203.0.113.7:8443"})
	if ans := keepAnswer(t, w.Body); ans.OK || ans.Error == "" || ans.Password != "" {
		t.Errorf("keep on a computer = %d %s, want a refusal", w.Code, w.Body)
	}
	if len(d.created) != 0 {
		t.Errorf("created %d containers on a computer", len(d.created))
	}
}

func TestALinkSaysDesktopOnlyOnADesktop(t *testing.T) {
	s := &Service{}
	if got := s.deployment(); got != "container" {
		t.Errorf("deployment without a platform = %q, want container", got)
	}
	s.SetPlatform(platform.Desktop{})
	if got := s.deployment(); got != "desktop" {
		t.Errorf("deployment on a desktop = %q", got)
	}
}
