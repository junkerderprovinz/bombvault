package store_test

import "testing"

func TestEachRepositoryKeepsItsTurnForEachNumberOfParts(t *testing.T) {
	r := newRepo(t)
	if part, err := r.CheckedPart("/backups/files", 20); err != nil || part != 0 {
		t.Fatalf("a repository nobody read is at part %d (%v)", part, err)
	}
	for _, s := range []struct {
		repo        string
		parts, part int
	}{{"/backups/files", 20, 3}, {"/backups/files", 10, 7}, {"/backups/vms", 20, 12}, {"/backups/files", 20, 4}} {
		if err := r.SaveCheckedPart(s.repo, s.parts, s.part); err != nil {
			t.Fatal(err)
		}
	}
	for _, w := range []struct {
		repo        string
		parts, part int
	}{{"/backups/files", 20, 4}, {"/backups/files", 10, 7}, {"/backups/vms", 20, 12}, {"/backups/vms", 10, 0}} {
		if part, err := r.CheckedPart(w.repo, w.parts); err != nil || part != w.part {
			t.Errorf("%s in %d parts is at %d (%v), want %d", w.repo, w.parts, part, err, w.part)
		}
	}
}
