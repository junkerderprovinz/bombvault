package api

import (
	"context"
	"errors"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// repairRig is a folder set with backups in a real repository that the test
// damages.
type repairRig struct {
	*resticFixture
	set store.FileSet
}

func newRepairRig(t *testing.T) *repairRig {
	t.Helper()
	f := newResticFixture(t)
	prev := repairPoll
	repairPoll = 20 * time.Millisecond
	t.Cleanup(func() { repairPoll = prev })
	f.noise("docs", "kept.bin", 1)
	set, err := f.st.CreateFileSet(store.FileSet{Name: "docs", Path: "src/docs", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	r := &repairRig{resticFixture: f, set: set}
	t.Cleanup(func() { _ = r.svc.StopRepair("files", "local") })
	r.backUp()
	return r
}

// noise writes a file that does not compress, so its data fills a pack.
func (f *resticFixture) noise(dir, name string, seed byte) {
	f.t.Helper()
	body := make([]byte, 1<<20)
	_, _ = rand.NewChaCha8([32]byte{seed}).Read(body)
	f.write(dir, map[string]string{name: string(body)})
}

func (r *repairRig) backUp() {
	r.t.Helper()
	if _, err := r.svc.BackupFileSet(context.Background(), r.set.ID); err != nil {
		r.t.Fatal(err)
	}
}

func (r *repairRig) stored(dir string) []string {
	r.t.Helper()
	repo, _ := r.repoOf("files")
	var out []string
	if err := filepath.WalkDir(filepath.Join(repo, dir), func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			out = append(out, p)
		}
		return err
	}); err != nil {
		r.t.Fatal(err)
	}
	return out
}

// damageData flips bytes in the biggest pack, which holds the noise.
func (r *repairRig) damageData() {
	r.t.Helper()
	size := func(p string) int64 {
		st, err := os.Stat(p)
		if err != nil {
			r.t.Fatal(err)
		}
		return st.Size()
	}
	p := slices.MaxFunc(r.stored("data"), func(p, q string) int { return int(size(p) - size(q)) })
	raw, err := os.ReadFile(p) //nolint:gosec // G304: a pack of this test's repository
	if err == nil {
		err = os.Chmod(p, 0o600)
	}
	if err == nil {
		copy(raw[len(raw)/3:], "damaged")
		err = os.WriteFile(p, raw, 0o600) //nolint:gosec // G703: as above
	}
	if err != nil {
		r.t.Fatal(err)
	}
}

func (r *repairRig) start() {
	r.t.Helper()
	if err := r.svc.StartRepair(context.Background(), "files", "local"); err != nil {
		r.t.Fatal(err)
	}
}

// reaches waits until the repair stands at one of the stages.
func (r *repairRig) reaches(stages ...string) repairView {
	r.t.Helper()
	var v repairView
	for range 1200 {
		reps, err := r.svc.Repairs()
		if err != nil {
			r.t.Fatal(err)
		}
		if len(reps) == 1 {
			if v = reps[0]; !v.Running && slices.Contains(stages, v.Stage) {
				return v
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	r.t.Fatalf("the repair stands at %+v, want %v", v, stages)
	return v
}

func (r *repairRig) answer(answer string) {
	r.t.Helper()
	if err := r.svc.AnswerRepair("files", "local", answer); err != nil {
		r.t.Fatal(err)
	}
}

func TestARepairBringsBackWhatIsStillOnTheServer(t *testing.T) {
	r := newRepairRig(t)
	r.damageData()
	r.start()

	asks := r.reaches(repairAskRemove, repairFailed, repairDone)
	if asks.Stage != repairAskRemove || asks.Packs != 1 {
		t.Fatalf("after reading everything: %+v, want a question about one damaged file", asks)
	}
	if op, _ := r.svc.domainBusy("files"); op == "repair" {
		t.Error("the repair holds the section while it waits for an answer")
	}
	r.answer(repairRemove)

	if done := r.reaches(repairAskTrim, repairDone, repairStuck, repairFailed); done.Stage != repairDone {
		t.Fatalf("the repair ended with %+v, want done without a second question", done)
	}
	repo, mode := r.repoOf("files")
	eng, _ := engineAs[repairEngine](r.svc.engine)
	if err := eng.CheckAllData(context.Background(), repo, mode); err != nil {
		t.Errorf("check after the repair: %v", err)
	}
	drill, ok, err := r.st.LatestRestoreDrillKind("files", "local", "subset")
	if err != nil || !ok || !drill.OK {
		t.Errorf("the last check of the section is %+v, %v, %v, want a clean one", drill, ok, err)
	}
	if _, err := os.Stat(r.svc.packCopies("files", "local")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the copies of the damaged files stay behind: %v", err)
	}
}

func TestARepairAsksBeforeItShortensOldBackups(t *testing.T) {
	r := newRepairRig(t)
	r.damageData()
	r.remove("docs", "kept.bin")
	r.noise("docs", "other.bin", 2)
	r.backUp()
	r.start()
	r.reaches(repairAskRemove, repairFailed)
	r.answer(repairRemove)

	asks := r.reaches(repairAskTrim, repairDone, repairStuck, repairFailed)
	if asks.Stage != repairAskTrim || asks.Shortened != 1 || len(asks.Lost) != 1 || filepath.Base(asks.Lost[0]) != "kept.bin" {
		t.Fatalf("before shortening: %+v, want one backup that loses kept.bin", asks)
	}
	if err := r.svc.AnswerRepair("files", "local", repairRemove); !errors.Is(err, errRepairNotAsked) {
		t.Errorf("an answer to another question = %v, want errRepairNotAsked", err)
	}
	r.answer(repairTrim)
	if done := r.reaches(repairDone, repairStuck, repairFailed); done.Stage != repairDone {
		t.Fatalf("the repair ended with %+v", done)
	}
}

func TestAnUnreadableBackupTurnsTheSectionRedAndTheRepairRemovesIt(t *testing.T) {
	r := newRepairRig(t)
	bad := r.stored("snapshots")[0]
	r.noise("docs", "kept.bin", 3)
	r.backUp()
	if err := os.Chmod(bad, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bad, []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := r.svc.CheckDomain(context.Background(), "files", "local"); err == nil {
		t.Fatal("the check passed over an unreadable backup")
	}
	if drill, ok, err := r.st.LatestRestoreDrillKind("files", "local", "subset"); err != nil || !ok || drill.OK {
		t.Errorf("the last check of the section is %+v, %v, %v, want a failed one", drill, ok, err)
	}

	want := []damagedPlace{{Domain: "files", Source: "local"}}
	if places, err := r.svc.Repairable(); err != nil || !slices.Equal(places, want) {
		t.Errorf("Repairable = %+v, %v, want %+v", places, err, want)
	}

	r.start()
	if asks := r.reaches(repairAskRemove, repairDone, repairStuck, repairFailed); asks.Stage != repairAskRemove || asks.Snapshots != 1 {
		t.Fatalf("after reading everything: %+v, want a question about one backup", asks)
	}
	r.answer(repairRemove)
	if done := r.reaches(repairAskTrim, repairDone, repairStuck, repairFailed); done.Stage != repairDone {
		t.Fatalf("the repair ended with %+v", done)
	}
	if places, err := r.svc.Repairable(); err != nil || len(places) != 0 {
		t.Errorf("Repairable after the repair = %+v, %v", places, err)
	}
}

func TestARepairWaitsForItsAnswerAcrossARestart(t *testing.T) {
	r := newRepairRig(t)
	r.damageData()
	r.start()
	r.reaches(repairAskRemove, repairFailed)
	if err := r.svc.StartRepair(context.Background(), "files", "local"); !errors.Is(err, errRepairRunning) {
		t.Errorf("a second start = %v, want errRepairRunning", err)
	}
	r.svc.WaitForSamples()
	r.svc = NewService(r.svc.cfg, r.st, r.svc.docker, r.svc.virsh, restic.Restic{Bin: "restic", CacheDir: filepath.Join(filepath.FromSlash(r.root), "cache")})
	t.Cleanup(r.svc.WaitForSamples)
	if v := r.reaches(repairAskRemove); v.Packs != 1 {
		t.Errorf("after the restart: %+v", v)
	}
	r.answer(repairRemove)
	r.reaches(repairDone)
}

func TestARepairRefusesAPlaceThatTakesNoDeletes(t *testing.T) {
	r := newRepairRig(t)
	n, err := r.st.UpsertOffsiteTarget(store.OffsiteTarget{Role: store.RoleRepo, Name: "archive", Repo: "backups/archive", Enabled: true, Immutable: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.st.WritePlacement(store.ItemRef{Domain: "files", Key: r.set.ID}, &store.HomeWrite{Repo: n.ID, Choice: store.RepoChosen}, nil, nil); err != nil {
		t.Fatal(err)
	}
	r.backUp()
	if err := r.svc.StartRepair(context.Background(), "files", "local"); err == nil {
		t.Error("the repair started although one of the places takes no deletes")
	}
	r.svc.recordDamage("files", "local", restic.ErrRepoDamaged)
	if places, err := r.svc.Repairable(); err != nil || len(places) != 0 {
		t.Errorf("Repairable = %+v, %v, want nothing to start", places, err)
	}
}

// trimEngine answers the previews one after another.
type trimEngine struct {
	repairEngine
	previews []restic.Trim
}

func (e *trimEngine) TrimSnapshots(context.Context, string, bool, restic.Mode) (restic.Trim, error) {
	next := e.previews[0]
	e.previews = e.previews[1:]
	return next, nil
}

func TestARepairAsksAgainWhenMoreWouldBeLost(t *testing.T) {
	shown := restic.Trim{Shortened: []string{"a"}, Lost: []string{"/docs/one"}}
	more := restic.Trim{Shortened: []string{"a"}, Lost: []string{"/docs/one", "/docs/two"}}
	places, targets := make([]store.RepairPlace, 1), make([]repairTarget, 1)
	eng := &trimEngine{previews: []restic.Trim{shown, shown, more, {}}}
	for i, want := range []bool{true, false, true, false} {
		worse, err := previewTrim(context.Background(), places, eng, targets)
		if err != nil || worse != want {
			t.Errorf("preview %d: worse = %v, %v, want %v", i, worse, err, want)
		}
	}
}

func TestARepairNamesLostFilesAsTheServerKnowsThem(t *testing.T) {
	f := newResticFixture(t)
	f.svc.cfg.HostMountRoot, f.svc.cfg.HostSourceRoot = "/host/user", "/mnt"
	if err := f.st.SaveRepair(store.Repair{
		Domain: "files", Source: "local", Stage: repairAskTrim,
		State: store.RepairState{Places: []store.RepairPlace{{Lost: []string{"/host/user/user/photos/a.jpg", "/boot/config"}}}},
	}); err != nil {
		t.Fatal(err)
	}
	reps, err := f.svc.Repairs()
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"/mnt/user/photos/a.jpg", "/boot/config"}; !slices.Equal(reps[0].Lost, want) {
		t.Errorf("lost = %q, want %q", reps[0].Lost, want)
	}
}

func TestStoppingARepairThatWaitsForTheSection(t *testing.T) {
	r := newRepairRig(t)
	r.start()
	r.reaches(repairDone)
	unlock := r.svc.lockDomain("files")
	defer unlock()
	rep, _, err := r.st.Repair("files", "local")
	if err != nil {
		t.Fatal(err)
	}
	rep.Stage = repairRead
	if err := r.svc.runRepair(rep); err != nil {
		t.Fatal(err)
	}
	stopped := make(chan error, 1)
	go func() { stopped <- r.svc.StopRepair("files", "local") }()
	select {
	case err := <-stopped:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("stopping waits for the section")
	}
	if reps, err := r.svc.Repairs(); err != nil || len(reps) != 0 {
		t.Errorf("after stopping: %+v, %v", reps, err)
	}
}
