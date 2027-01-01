package restic_test

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/restic"
)

type repairBench struct {
	t          *testing.T
	r          restic.Restic
	m          restic.Mode
	repo, data string
}

func newRepairBench(t *testing.T) *repairBench {
	t.Helper()
	if _, err := exec.LookPath("restic"); err != nil {
		t.Skip("no restic")
	}
	dir := resolved(t, t.TempDir())
	b := &repairBench{t: t, r: restic.Restic{Bin: "restic", CacheDir: filepath.Join(dir, "cache")}, repo: filepath.Join(dir, "repo"), data: filepath.Join(dir, "data")}
	if err := b.r.Init(context.Background(), b.repo, b.m); err != nil {
		t.Fatal(err)
	}
	return b
}

// write stores a file that does not compress.
func (b *repairBench) write(name string, seed byte) {
	b.t.Helper()
	p := filepath.Join(b.data, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		b.t.Fatal(err)
	}
	content := make([]byte, 2<<20)
	_, _ = rand.NewChaCha8([32]byte{seed}).Read(content)
	if err := os.WriteFile(p, content, 0o600); err != nil {
		b.t.Fatal(err)
	}
}

func (b *repairBench) backup(tag string) {
	b.t.Helper()
	if _, err := b.r.Backup(context.Background(), b.repo, []string{b.data}, []string{tag}, b.m); err != nil {
		b.t.Fatal(err)
	}
}

func (b *repairBench) files(dir string) []string {
	b.t.Helper()
	var out []string
	err := filepath.WalkDir(filepath.Join(b.repo, dir), func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			out = append(out, p)
		}
		return err
	})
	if err != nil {
		b.t.Fatal(err)
	}
	return out
}

func (b *repairBench) damage(p string) string {
	b.t.Helper()
	raw, err := os.ReadFile(p) //nolint:gosec // G304: a pack of this test's repository
	if err != nil {
		b.t.Fatal(err)
	}
	if err := os.Chmod(p, 0o600); err != nil {
		b.t.Fatal(err)
	}
	copy(raw[len(raw)/3:], "damaged")
	if err := os.WriteFile(p, raw, 0o600); err != nil { //nolint:gosec // G703: as above
		b.t.Fatal(err)
	}
	return filepath.Base(p)
}

func (b *repairBench) biggest(dir string) string {
	b.t.Helper()
	size := func(p string) int64 {
		st, err := os.Stat(p)
		if err != nil {
			b.t.Fatal(err)
		}
		return st.Size()
	}
	return slices.MaxFunc(b.files(dir), func(p, q string) int { return cmp.Compare(size(p), size(q)) })
}

func (b *repairBench) newFiles(dir string, before []string) []string {
	b.t.Helper()
	return slices.DeleteFunc(b.files(dir), func(p string) bool { return slices.Contains(before, p) })
}

func TestARepairMakesADamagedRepositoryWholeAgain(t *testing.T) {
	b := newRepairBench(t)
	ctx := context.Background()
	b.write("stays.bin", 1)
	b.backup("files:one")
	pack := b.damage(b.biggest("data"))
	before := b.files("snapshots")
	b.write("later.bin", 2)
	b.backup("files:one")
	snapshot := b.damage(b.newFiles("snapshots", before)[0])

	found := restic.DamageOf(b.r.CheckAllData(ctx, b.repo, b.m))
	if !slices.Equal(found.Packs, []string{pack}) || !slices.Equal(found.Snapshots, []string{snapshot}) {
		t.Fatalf("damage = %+v, want pack %s and snapshot %s", found, pack, snapshot)
	}

	if err := b.r.RepairIndex(ctx, b.repo, b.m); err != nil {
		t.Fatal(err)
	}
	if err := b.r.ForgetUnreadable(ctx, b.repo, found.Snapshots, b.m); err != nil {
		t.Fatal(err)
	}
	kept := t.TempDir()
	if err := b.r.RepairPacks(ctx, b.repo, kept, found.Packs, b.m); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(kept, "pack-"+pack)); err != nil {
		t.Errorf("no copy of the damaged pack: %v", err)
	}
	b.backup("files:one")
	if left, err := b.r.TrimSnapshots(ctx, b.repo, true, b.m); err != nil || len(left.Shortened)+len(left.Gone) != 0 {
		t.Errorf("after a new backup the repair still wants to remove %+v, %v", left, err)
	}
	if err := b.r.CheckAllData(ctx, b.repo, b.m); err != nil {
		t.Errorf("check after the repair: %v", err)
	}
}

func TestAPreviewNamesTheFilesThatCannotComeBack(t *testing.T) {
	b := newRepairBench(t)
	ctx := context.Background()
	b.write("odd näme.bin", 3)
	b.backup("files:one")
	pack := b.damage(b.biggest("data"))
	if err := os.RemoveAll(b.data); err != nil {
		t.Fatal(err)
	}
	b.write("other.bin", 4)
	b.backup("files:one")
	if err := b.r.RepairPacks(ctx, b.repo, t.TempDir(), []string{pack}, b.m); err != nil {
		t.Fatal(err)
	}

	preview, err := b.r.TrimSnapshots(ctx, b.repo, true, b.m)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Shortened) != 1 || len(preview.Lost) != 1 || !strings.HasSuffix(preview.Lost[0], "/odd näme.bin") {
		t.Errorf("preview = %+v, want one snapshot that loses odd näme.bin", preview)
	}
	again, err := b.r.TrimSnapshots(ctx, b.repo, true, b.m)
	if err != nil || len(again.Shortened) != 1 {
		t.Errorf("the preview changed the repository: %+v, %v", again, err)
	}
	done, err := b.r.TrimSnapshots(ctx, b.repo, false, b.m)
	if err != nil || !slices.Equal(done.Lost, preview.Lost) {
		t.Errorf("repair = %+v, %v, want what the preview said", done, err)
	}
	if err := b.r.CheckAllData(ctx, b.repo, b.m); err != nil {
		t.Errorf("check after the repair: %v", err)
	}
}

func TestASharedRepositoryIsNotRepaired(t *testing.T) {
	r := restic.Restic{Bin: "restic-must-not-run"}
	for _, m := range []restic.Mode{{Sharing: restic.SharingMember}, {Sharing: restic.SharingOwner}} {
		_, trim := r.TrimSnapshots(context.Background(), "/repo", false, m)
		for what, err := range map[string]error{
			"index":     r.RepairIndex(context.Background(), "/repo", m),
			"packs":     r.RepairPacks(context.Background(), "/repo", "", []string{"a"}, m),
			"snapshots": r.ForgetUnreadable(context.Background(), "/repo", []string{"a"}, m),
			"trim":      trim,
		} {
			if !errors.Is(err, restic.ErrSharedRepair) {
				t.Errorf("%s with %+v = %v, want ErrSharedRepair", what, m.Sharing, err)
			}
		}
	}
}
