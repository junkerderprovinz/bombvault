package api

import (
	"context"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/restic"
)

// prunedFixture is a containers section on its own repository and a named one,
// with a policy, right after a batched prune.
func prunedFixture(t *testing.T) (*placementFixture, string) {
	t.Helper()
	f := newPlacementFixture(t)
	nas := f.namedRepo("NAS", "nas")
	f.container("nginx", nas.ID)
	localKeepLast(t, f, 1)
	f.svc.PruneAfterBulk(context.Background(), "containers")
	if len(f.eng.prunes) != 2 {
		t.Fatalf("a domain never pruned before reached %v, want both repositories", f.eng.prunes)
	}
	f.eng.prunes = nil
	return f, f.root + "/nas"
}

func forgetNginx(t *testing.T, f *placementFixture, repo string) {
	t.Helper()
	if err := f.svc.forgetWithLockHeal(context.Background(), repo, restic.RetentionPolicy{KeepLast: 1}, restic.Mode{}, []string{"container:nginx"}, false); err != nil {
		t.Fatal(err)
	}
}

func TestTheBatchedPruneSkipsARoundWhoseForgetsRemovedNothing(t *testing.T) {
	f, nas := prunedFixture(t)
	forgetNginx(t, f, nas)

	f.svc.PruneAfterBulk(context.Background(), "containers")
	if len(f.eng.prunes) != 0 {
		t.Fatalf("nothing was forgotten, yet the batched prune ran on %v", f.eng.prunes)
	}
}

func TestTheBatchedPruneRunsWhenAForgetRemovedSnapshots(t *testing.T) {
	f, nas := prunedFixture(t)
	f.hold(nas,
		restic.Snapshot{ID: "aa11", Time: "2026-12-01T03:00:00Z", Tags: []string{"container:nginx"}},
		restic.Snapshot{ID: "bb22", Time: "2026-12-02T03:00:00Z", Tags: []string{"container:nginx"}},
	)
	forgetNginx(t, f, nas)

	f.svc.PruneAfterBulk(context.Background(), "containers")
	if len(f.eng.prunes) != 2 {
		t.Fatalf("a forget removed a snapshot, the batched prune reached %v, want both repositories", f.eng.prunes)
	}
	f.eng.prunes = nil
	f.svc.PruneAfterBulk(context.Background(), "containers")
	if len(f.eng.prunes) != 0 {
		t.Fatalf("the prune already took back that space, yet the next round pruned %v", f.eng.prunes)
	}
}

func TestTheBatchedPruneRunsOnceAWeekWithoutForgets(t *testing.T) {
	f, _ := prunedFixture(t)
	old := time.Now().Add(-8 * 24 * time.Hour).Unix()
	if _, err := f.db.Exec(`UPDATE runs SET started_at = ?, finished_at = ? WHERE kind = 'prune'`, old, old); err != nil {
		t.Fatal(err)
	}

	f.svc.PruneAfterBulk(context.Background(), "containers")
	if len(f.eng.prunes) != 2 {
		t.Fatalf("eight days after the last prune the batched prune reached %v, want both repositories", f.eng.prunes)
	}
}
