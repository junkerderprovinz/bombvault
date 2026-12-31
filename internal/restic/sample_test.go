package restic_test

import (
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/progress"
	"github.com/junkerderprovinz/bombvault/internal/restic"
)

func TestASampleSplitsTheRepositoryOnlyIntoEqualParts(t *testing.T) {
	for percent, want := range map[int]int{0: 100, 1: 100, 4: 25, 5: 20, 10: 10, 50: 2, 3: 0, 30: 0, 60: 0, 100: 0, 250: 0} {
		if got := (restic.Sample{Percent: percent}).Parts(); got != want {
			t.Errorf("%d%% makes %d parts, want %d", percent, got, want)
		}
	}
}

func TestASampleNamesItsPart(t *testing.T) {
	for want, s := range map[string]restic.Sample{
		"3/20":    {Percent: 5, Part: 3},
		"100/100": {Percent: 1, Part: 100},
		"5%":      {Percent: 5},
		"60%":     {Percent: 60},
		"100%":    {Percent: 100},
	} {
		if got := s.String(); got != want {
			t.Errorf("%+v is %q, want %q", s, got, want)
		}
	}
}

// packIDs lists the pack files of a local repository.
func packIDs(t *testing.T, repo string) []string {
	t.Helper()
	var ids []string
	err := filepath.WalkDir(filepath.Join(repo, "data"), func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			ids = append(ids, d.Name())
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return ids
}

func TestTheTurnsReadEveryPackOnceAndLeaveOutEmptyParts(t *testing.T) {
	if _, err := exec.LookPath("restic"); err != nil {
		t.Skip("no restic")
	}
	dir := resolved(t, t.TempDir())
	repo := filepath.Join(dir, "repo")
	file := filepath.Join(dir, "file")
	r, m, ctx := restic.Restic{Bin: "restic"}, restic.Mode{}, context.Background()
	if err := r.Init(ctx, repo, m); err != nil {
		t.Fatal(err)
	}
	if next, err := r.NextSample(ctx, repo, restic.Sample{Percent: 5, Part: 7}, m); err != nil || next.Part != 0 {
		t.Fatalf("a repository without packs has %s next (%v), want no part", next, err)
	}
	for i := range 4 {
		if err := os.WriteFile(file, []byte("file "+strconv.Itoa(i)), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := r.Backup(ctx, repo, []string{file}, nil, m); err != nil {
			t.Fatal(err)
		}
	}
	packs := packIDs(t, repo)
	perPart := map[int]int64{}
	for _, id := range packs {
		first, err := strconv.ParseUint(id[:2], 16, 8)
		if err != nil {
			t.Fatal(err)
		}
		perPart[int(first)%20+1]++
	}

	sample := restic.Sample{Percent: 5}
	var turns []int
	for range perPart {
		var err error
		if sample, err = r.NextSample(ctx, repo, sample, m); err != nil {
			t.Fatal(err)
		}
		var read int64
		counted := progress.WithCountSink(ctx, func(c progress.CountProgress) {
			if c.Unit == "packs" {
				read = c.Total
			}
		})
		if err := r.CheckData(counted, repo, sample, m); err != nil {
			t.Fatal(err)
		}
		if read == 0 || read != perPart[sample.Part] {
			t.Errorf("part %s read %d packs, want %d", sample, read, perPart[sample.Part])
		}
		turns = append(turns, sample.Part)
	}
	if !slices.IsSorted(turns) || len(slices.Compact(slices.Clone(turns))) != len(perPart) {
		t.Errorf("turns %v, want each of the %d parts with packs once", turns, len(perPart))
	}
	if next, err := r.NextSample(ctx, repo, sample, m); err != nil || next.Part != turns[0] {
		t.Errorf("after the last part comes %s (%v), want part %d again", next, err, turns[0])
	}
}
