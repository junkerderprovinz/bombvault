package api

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/errcode"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// sampledEngine writes down which sample each check read.
type sampledEngine struct {
	ResticEngine
	samples *[]string
}

func (e sampledEngine) CheckData(ctx context.Context, repo string, sample restic.Sample, mode restic.Mode) error {
	*e.samples = append(*e.samples, sample.String())
	return e.ResticEngine.CheckData(ctx, repo, sample, mode)
}

func TestARoundOfChecksFindsADamagedPackWhereverItLies(t *testing.T) {
	f := newResticFixture(t)
	for i := range 3 {
		f.write("docs", map[string]string{"letter.txt": "letter " + strconv.Itoa(i)})
		f.backup("files", "docs", "fileset:docs")
	}
	repo, _ := f.repoOf("files")
	var packs []string
	err := filepath.WalkDir(filepath.Join(filepath.FromSlash(repo), "data"), func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			packs = append(packs, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	check := func() error {
		_, err := f.svc.RunRestoreDrill(context.Background(), "files", "local", "subset", false)
		return err
	}
	// Every check reads at least one pack, so a round takes no more checks
	// than there are packs.
	for _, pack := range packs {
		if err := flipFirstByte(pack); err != nil {
			t.Fatal(err)
		}
		found := false
		for range packs {
			if check() != nil {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("%d checks of %d packs passed over the damage in %s", len(packs), len(packs), filepath.Base(pack))
		}
		if err := flipFirstByte(pack); err != nil {
			t.Fatal(err)
		}
		if err := check(); err != nil {
			t.Fatalf("a check of the mended repository: %v", err)
		}
	}
}

func TestACheckThatFindsADamagedPackIsRecordedWithItsCodeAndThePack(t *testing.T) {
	f := newResticFixture(t)
	f.write("docs", map[string]string{"letter.txt": "letter"})
	f.backup("files", "docs", "fileset:docs")
	set, err := f.svc.store.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	set.DrillsSubsetPct = 100
	if err := f.svc.store.UpdateSettings(set); err != nil {
		t.Fatal(err)
	}
	repo, _ := f.repoOf("files")
	packs, err := filepath.Glob(filepath.Join(filepath.FromSlash(repo), "data", "*", "*"))
	if err != nil || len(packs) == 0 {
		t.Fatalf("packs %v, %v", packs, err)
	}
	if err := flipFirstByte(packs[0]); err != nil {
		t.Fatal(err)
	}

	drill, err := f.svc.RunRestoreDrill(context.Background(), "files", "local", "subset", false)
	if code := errcode.ClassifyError(err); code != errcode.RepoDamaged {
		t.Errorf("the answer to the check has code %q, want %q: %v", code, errcode.RepoDamaged, err)
	}
	pack := filepath.Base(packs[0])
	if !strings.Contains(drill.Detail, pack) {
		t.Errorf("the drill says %q, without pack %s", drill.Detail, pack)
	}
	runs, err := f.svc.store.ListRuns(10)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(runs, func(r store.Run) bool { return r.Kind == "drill" })
	if i < 0 {
		t.Fatalf("no run of the check in %+v", runs)
	}
	if runs[i].ErrorCode != errcode.RepoDamaged || !strings.Contains(runs[i].Error, pack) {
		t.Errorf("run = %q with code %q", runs[i].Error, runs[i].ErrorCode)
	}
	domains, err := f.svc.DomainStatus()
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range domains {
		if d.Domain == "files" && d.VerifiedCode != errcode.RepoDamaged {
			t.Errorf("the status has code %q, want %q", d.VerifiedCode, errcode.RepoDamaged)
		}
	}
}

func TestAPhoneChecksTheNextPartOfAPlaceEachTime(t *testing.T) {
	f := rootedPhone(t)
	f.write("photos", map[string]string{"one.jpg": "1"})
	f.backUpFolder(f.fileSet("photos").ID)
	var samples []string
	f.svc.engine = sampledEngine{f.svc.engine, &samples}
	f.checkEnd()
	f.checkEnd()
	wantTwoParts(t, samples)
}

func TestAPhoneCarriesOnWithTheRoundOfAShareItReadBefore(t *testing.T) {
	f := rootedPhone(t)
	f.write("photos", map[string]string{"one.jpg": "1", "two.jpg": "2"})
	f.backUpFolder(f.fileSet("photos").ID)
	var samples []string
	f.svc.engine = everyPartHoldsPacks{sampledEngine{f.svc.engine, &samples}}
	for _, percent := range []int{5, 5, 50, 30, 100, 5, 50} {
		f.setCheck(map[string]any{"percent": percent})
		if end := f.checkEnd(); end["error"] != "" {
			t.Fatalf("a check of %d%%: %v", percent, end)
		}
	}
	if want := []string{"1/20", "2/20", "1/2", "30%", "100%", "3/20", "2/2"}; !slices.Equal(samples, want) {
		t.Errorf("read %v, want %v", samples, want)
	}
}

// everyPartHoldsPacks moves on by one part, as in a repository large enough
// for each of its parts to hold packs.
type everyPartHoldsPacks struct{ sampledEngine }

func (everyPartHoldsPacks) NextSample(_ context.Context, _ string, last restic.Sample, _ restic.Mode) (restic.Sample, error) {
	return restic.Sample{Percent: last.Percent, Part: last.Part%last.Parts() + 1}, nil
}

func TestADeepCheckOfAReceivedRepositoryTakesTheNextPart(t *testing.T) {
	f := newResticFixture(t)
	appKey, sendingKey := strings.Repeat("ab", 32), strings.Repeat("cd", 32)
	repo := seedReceivedRepo(t, sendingKey)
	s := receiverTestService(appKey)
	s.store = f.st
	var samples []string
	s.engine = sampledEngine{s.engine, &samples}
	rr := makeReceivedRepo(t, appKey, sendingKey, repo, 5)
	for _, deep := range []bool{true, false, true} {
		if res := s.receiverCheck(context.Background(), rr, deep); !res.OK {
			t.Fatalf("check: %+v", res)
		}
	}
	wantTwoParts(t, samples)
}

// wantTwoParts is two checks that read a different one of 20 parts each.
func wantTwoParts(t *testing.T, samples []string) {
	t.Helper()
	parts := slices.Compact(slices.Clone(samples))
	if len(samples) != 2 || len(parts) != 2 || slices.ContainsFunc(parts, func(p string) bool { return !strings.HasSuffix(p, "/20") }) {
		t.Fatalf("read %v, want two parts of 20", samples)
	}
}

func TestAnIntegrityCheckThatFindsDamageTurnsTheSectionRed(t *testing.T) {
	f := newResticFixture(t)
	f.write("docs", map[string]string{"letter.txt": "letter"})
	f.backup("files", "docs", "fileset:docs")
	ctx := context.Background()
	if _, err := f.svc.RunRestoreDrill(ctx, "files", "local", "subset", false); err != nil {
		t.Fatal(err)
	}
	verified := func() DomainStatusEntry {
		t.Helper()
		domains, err := f.svc.DomainStatus()
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(domains, func(d DomainStatusEntry) bool { return d.Domain == "files" })
		return domains[i]
	}
	if err := f.svc.CheckDomain(ctx, "files", "local"); err != nil {
		t.Fatal(err)
	}
	if !verified().LastVerifiedOK {
		t.Fatal("a sound repository does not count as verified")
	}

	repo, _ := f.repoOf("files")
	packs, err := filepath.Glob(filepath.Join(filepath.FromSlash(repo), "data", "*", "*"))
	if err != nil || len(packs) == 0 {
		t.Fatalf("packs %v, %v", packs, err)
	}
	if err := os.Remove(packs[0]); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.CheckDomain(ctx, "files", "local"); err == nil {
		t.Fatal("the check passed over a missing pack")
	}
	if got := verified(); got.LastVerifiedOK || got.VerifiedCode != errcode.RepoDamaged {
		t.Errorf("after the check verified = %v with code %q", got.LastVerifiedOK, got.VerifiedCode)
	}
}
