package api

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/keydeposit"
	"github.com/junkerderprovinz/bombvault/internal/restic"
)

func TestPruneOfAKeptRepoWaitsForABackupOfTheSection(t *testing.T) {
	n := newNodeUnderTest(t)
	n.adopt(t)
	repos := &agingRepos{}
	n.node.svc.engine = repos
	n.node.svc.cfg.HostMountRoot = t.TempDir()
	kept := []nodePlacement{{Domain: "containers", Repo: "rest:https://203.0.113.7:8443/" + nodeRestUser + "/containers", Kept: true}}
	if w := n.call(t, keydeposit.ProofNodePlacement, nodePlacementPath, kept); w.Code != http.StatusOK {
		t.Fatalf("placement = %d %s", w.Code, w.Body)
	}
	svc := n.node.svc
	unlockBackup := svc.lockDomain("containers")
	done := make(chan error, 1)
	go func() {
		done <- svc.pruneKeptRepo(context.Background(), "containers", restic.RetentionPolicy{KeepLast: 3, Direct: true})
	}()
	select {
	case err := <-done:
		t.Fatalf("the prune ended while a backup of the section holds the repository: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	repos.mu.Lock()
	touched := len(repos.forgets) + len(repos.prunes)
	repos.mu.Unlock()
	if touched != 0 {
		t.Errorf("the prune touched the repository %d times while a backup holds it", touched)
	}
	unlockBackup()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("prune after the backup: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the prune did not run once the backup let go")
	}
}
