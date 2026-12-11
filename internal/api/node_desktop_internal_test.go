package api

import (
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/keydeposit"
	"github.com/junkerderprovinz/bombvault/internal/platform"
	"github.com/junkerderprovinz/bombvault/internal/store"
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
	s.SetPlatform(platform.Rescue{})
	if got := s.deployment(); got != "rescue" {
		t.Errorf("deployment on the rescue stick = %q", got)
	}
}

// plannedHere makes in an instance that runs on its own and that home, which
// adopted it through the group, told it plans its backups.
func plannedHere(t *testing.T, in *instance) {
	t.Helper()
	if err := in.st.SetNodeLinkHome(store.NodeLink{HomeID: "home", KeyEnc: []byte{1}, HomeKey: []byte{2}}); err != nil {
		t.Fatal(err)
	}
	if err := in.st.SetNodeLinkAdopted("home", 1); err != nil {
		t.Fatal(err)
	}
	if err := in.st.SetNodePlanner("home"); err != nil {
		t.Fatal(err)
	}
}

func TestAServerHomePlansNeverBacksUpTheBackupsItKeepsForHome(t *testing.T) {
	in := newInstance(t, "vps", strings.Repeat("c3", 32))
	kept := path.Join(in.svc.cfg.HostMountRoot, nodeRestFolder)
	if slices.Contains(in.svc.fileSetExcludes(nil, nil), kept) {
		t.Fatal("an instance on its own plan leaves out a folder it keeps for nobody")
	}
	plannedHere(t, in)
	if !slices.Contains(in.svc.fileSetExcludes(nil, nil), kept) {
		t.Errorf("excludes %v leave the backups kept for home in", in.svc.fileSetExcludes(nil, nil))
	}
}
