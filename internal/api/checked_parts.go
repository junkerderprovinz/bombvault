package api

import (
	"context"
	"log"

	"github.com/junkerderprovinz/bombvault/internal/restic"
)

// checkNextPart reads percent of repo's packs back. Checks of one repository
// take its parts in turn, so that a full round has read every pack, and a part
// comes again until a check of it passes. Percentages that do not divide 100
// have no such parts and leave the choice to restic, which picks at random.
//
// A turn that cannot be looked up is no verdict on the backups, so the check
// then reads a random sample too.
func (s *Service) checkNextPart(ctx context.Context, repo string, percent int, mode restic.Mode) error {
	sample := restic.Sample{Percent: percent}
	parts := sample.Parts()
	if parts == 0 {
		return s.engine.CheckData(ctx, repo, sample, mode)
	}
	last, err := s.store.CheckedPart(repo, parts)
	if err == nil {
		var next restic.Sample
		if next, err = s.engine.NextSample(ctx, repo, restic.Sample{Percent: percent, Part: last}, mode); err == nil {
			sample = next
		}
	}
	if err != nil {
		log.Printf("api: check: reading a random sample instead of the next part: %v", err)
	}
	if err := s.engine.CheckData(ctx, repo, sample, mode); err != nil || sample.Part == 0 {
		return err
	}
	if err := s.store.SaveCheckedPart(repo, parts, sample.Part); err != nil {
		log.Printf("api: check: the same part comes again next time: %v", err)
	}
	return nil
}
