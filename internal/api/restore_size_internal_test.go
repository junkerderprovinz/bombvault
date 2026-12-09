package api

import (
	"context"
	"errors"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/restic"
)

// sizeEngine knows a few snapshots and what a restore-size walk of each one
// reports, and counts the walks.
type sizeEngine struct {
	ResticEngine
	snaps map[string]restic.Snapshot
	walk  map[string]int64
	walks []string
}

func (e *sizeEngine) Snapshot(_ context.Context, _, id string, _ restic.Mode) (restic.Snapshot, error) {
	sn, ok := e.snaps[id]
	if !ok {
		return restic.Snapshot{}, errors.New("restic snapshots: snapshot not found")
	}
	return sn, nil
}

func (e *sizeEngine) StatsRestoreSize(_ context.Context, _, id string, _ restic.Mode) (int, int64, error) {
	e.walks = append(e.walks, id)
	bytes, ok := e.walk[id]
	if !ok {
		return 0, 0, errors.New("restic stats: no such snapshot")
	}
	return 0, bytes, nil
}

func summarized(id string, bytes uint64) restic.Snapshot {
	return restic.Snapshot{ID: id, Summary: &restic.SnapshotSummary{TotalBytesProcessed: bytes}}
}

func TestARestoreThatFitsByItsSummaryIsNotWalked(t *testing.T) {
	eng := &sizeEngine{snaps: map[string]restic.Snapshot{"a": summarized("a", 400)}, walk: map[string]int64{"a": 400}}
	svc := &Service{engine: eng}

	over, err := svc.restoreOverflow(context.Background(), "repo", []string{"a"}, restic.Mode{}, 500)
	if err != nil || over != 0 {
		t.Fatalf("restoreOverflow = %d, %v; want 0, nil", over, err)
	}
	if len(eng.walks) != 0 {
		t.Fatalf("the summary proved the fit, yet the tree was walked: %v", eng.walks)
	}
}

func TestAShortfallBySummaryIsConfirmedByTheWalk(t *testing.T) {
	// Hard links count once per path in a summary, so it can read far above
	// what a restore writes.
	eng := &sizeEngine{snaps: map[string]restic.Snapshot{"a": summarized("a", 900)}, walk: map[string]int64{"a": 300}}
	svc := &Service{engine: eng}

	over, err := svc.restoreOverflow(context.Background(), "repo", []string{"a"}, restic.Mode{}, 500)
	if err != nil || over != 0 {
		t.Fatalf("restoreOverflow = %d, %v; want 0, nil since the walk fits", over, err)
	}
	if len(eng.walks) != 1 {
		t.Fatalf("a shortfall by the summary must be measured again, walks %v", eng.walks)
	}
}

func TestAShortfallTheWalkConfirmsIsReported(t *testing.T) {
	eng := &sizeEngine{snaps: map[string]restic.Snapshot{"a": summarized("a", 900)}, walk: map[string]int64{"a": 800}}
	svc := &Service{engine: eng}

	over, err := svc.restoreOverflow(context.Background(), "repo", []string{"a"}, restic.Mode{}, 500)
	if err != nil || over != 800 {
		t.Fatalf("restoreOverflow = %d, %v; want 800, nil", over, err)
	}
}

func TestSnapshotsWithoutASummaryAreWalkedAndSummed(t *testing.T) {
	eng := &sizeEngine{
		snaps: map[string]restic.Snapshot{"a": {ID: "a"}, "b": summarized("b", 100)},
		walk:  map[string]int64{"a": 300, "b": 300},
	}
	svc := &Service{engine: eng}

	over, err := svc.restoreOverflow(context.Background(), "repo", []string{"a", "b"}, restic.Mode{}, 500)
	if err != nil || over != 600 {
		t.Fatalf("restoreOverflow = %d, %v; want 600, nil", over, err)
	}
}

func TestAWalkThatFailsIsAnErrorAndNoShortfall(t *testing.T) {
	eng := &sizeEngine{snaps: map[string]restic.Snapshot{"a": {ID: "a"}}}
	svc := &Service{engine: eng}

	over, err := svc.restoreOverflow(context.Background(), "repo", []string{"a"}, restic.Mode{}, 500)
	if err == nil || over != 0 {
		t.Fatalf("restoreOverflow = %d, %v; want 0 and the walk's error", over, err)
	}
}

func TestSnapshotSizeReadsTheSummaryAndWalksOnlyWithoutOne(t *testing.T) {
	eng := &sizeEngine{walk: map[string]int64{"old": 70}}
	svc := &Service{engine: eng}

	if got, err := svc.snapshotSize(context.Background(), "repo", summarized("new", 40), restic.Mode{}); err != nil || got != 40 {
		t.Fatalf("summarized snapshot: %d, %v; want 40", got, err)
	}
	if got, err := svc.snapshotSize(context.Background(), "repo", restic.Snapshot{ID: "old"}, restic.Mode{}); err != nil || got != 70 {
		t.Fatalf("snapshot from before 0.17: %d, %v; want the walk's 70", got, err)
	}
	if len(eng.walks) != 1 || eng.walks[0] != "old" {
		t.Fatalf("walks = %v, want only the snapshot without a summary", eng.walks)
	}
}
