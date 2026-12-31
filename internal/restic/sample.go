package restic

import (
	"context"
	"encoding/hex"
	"fmt"
	"strings"
)

// Sample is the share of a repository's pack files a check reads.
type Sample struct {
	// Percent is clamped to 1..100.
	Percent int
	// Part is the one of Parts to read, counted from 1. Without it restic
	// picks the packs at random.
	Part int
}

func (s Sample) percent() int { return min(max(s.Percent, 1), 100) }

// Parts is how many parts of this size make up the whole repository, or 0 when
// they do not add up to it and for a full read.
func (s Sample) Parts() int {
	p := s.percent()
	if p == 100 || 100%p != 0 {
		return 0
	}
	return 100 / p
}

// String is the sample as --read-data-subset takes it.
func (s Sample) String() string {
	if s.Part > 0 {
		return fmt.Sprintf("%d/%d", s.Part, s.Parts())
	}
	return fmt.Sprintf("%d%%", s.percent())
}

// NextSample returns last with the next part that holds packs, starting over
// after the final one. A small repository has parts without a single pack, and
// a check of one of those passes without reading anything. Part is 0 when
// there are no packs at all. last has to be a sample that has parts.
func (r Restic) NextSample(ctx context.Context, repo string, last Sample, m Mode) (Sample, error) {
	out, err := r.run(ctx, noLockArgs(repo, m, "list", "packs"), m)
	if err != nil {
		return Sample{}, fmt.Errorf("list packs: %w", err)
	}
	parts := last.Parts()
	filled := make([]bool, parts)
	for _, id := range strings.Fields(string(out)) {
		// restic puts a pack into a part by the first byte of its ID.
		if raw, err := hex.DecodeString(id); err == nil {
			filled[int(raw[0])%parts] = true
		}
	}
	next := Sample{Percent: last.Percent}
	for i := range parts {
		if at := (last.Part + i) % parts; filled[at] {
			next.Part = at + 1
			break
		}
	}
	return next, nil
}
