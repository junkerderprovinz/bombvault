package api

import (
	"context"

	"github.com/junkerderprovinz/bombvault/internal/restic"
)

// snapshotSize returns the bytes a restore of sn writes. The summary restic
// stores with every snapshot since 0.17 answers without walking the tree; only
// an older snapshot is measured by restic stats.
func (s *Service) snapshotSize(ctx context.Context, repo string, sn restic.Snapshot, mode restic.Mode) (int64, error) {
	if sn.Summary != nil {
		return clampToInt64(sn.Summary.TotalBytesProcessed), nil
	}
	_, bytes, err := s.engine.StatsRestoreSize(ctx, repo, sn.ID, mode)
	return bytes, err
}

// restoreOverflow returns the bytes restoring the snapshots writes when they do
// not fit in free, and 0 when they fit. A summary counts a hard link once per
// path, so it can prove a fit but never a shortfall: that, and any snapshot
// without a summary, is measured by restic stats.
func (s *Service) restoreOverflow(ctx context.Context, repo string, ids []string, mode restic.Mode, free uint64) (int64, error) {
	var bound uint64
	for _, id := range ids {
		sn, err := s.engine.Snapshot(ctx, repo, id, mode)
		if err != nil || sn.Summary == nil {
			bound = free + 1
			break
		}
		bound += sn.Summary.TotalBytesProcessed
	}
	if bound <= free {
		return 0, nil
	}
	var need int64
	for _, id := range ids {
		_, bytes, err := s.engine.StatsRestoreSize(ctx, repo, id, mode)
		if err != nil {
			return 0, err
		}
		need += bytes
	}
	if need <= 0 || uint64(need) <= free {
		return 0, nil
	}
	return need, nil
}
