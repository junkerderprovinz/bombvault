package store_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

// TestUpsertOffsiteTargetEmptyRepoRejected expects a blank or whitespace-only
// repo to be refused without writing anything.
func TestUpsertOffsiteTargetEmptyRepoRejected(t *testing.T) {
	db := store.OpenMem(t)
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	r := store.New(db)

	for _, repo := range []string{"", "   "} {
		if _, err := r.UpsertOffsiteTarget(store.OffsiteTarget{Domain: "containers", Name: "Bad", Repo: repo}); !errors.Is(err, store.ErrEmptyOffsiteRepo) {
			t.Fatalf("UpsertOffsiteTarget(repo=%q) err = %v, want ErrEmptyOffsiteRepo", repo, err)
		}
	}
	all, err := r.ListOffsiteTargets()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 0 {
		t.Fatalf("a rejected empty-repo upsert must write nothing, got %d rows", len(all))
	}
}

// TestOffsiteTargetOrderBreaksTiesById: rows sharing a domain's sort_order and
// created_at must still come back in a fixed order rather than whatever
// SQLite happens to return.
func TestOffsiteTargetOrderBreaksTiesById(t *testing.T) {
	db := store.OpenMem(t)
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	r := store.New(db)

	for _, id := range []string{"z", "a", "m"} {
		if _, err := r.UpsertOffsiteTarget(store.OffsiteTarget{
			ID: id, Domain: "containers", Repo: "s3:" + id, CreatedAt: 1000, SortOrder: 0, Enabled: true,
		}); err != nil {
			t.Fatal(err)
		}
	}

	all, err := r.ListOffsiteTargets()
	if err != nil {
		t.Fatalf("ListOffsiteTargets: %v", err)
	}
	if len(all) != 3 || all[0].ID != "a" || all[1].ID != "m" || all[2].ID != "z" {
		t.Fatalf("ListOffsiteTargets order = [%s, %s, %s], want [a, m, z]", all[0].ID, all[1].ID, all[2].ID)
	}

	dom, err := r.OffsiteTargetsForDomain("containers")
	if err != nil {
		t.Fatalf("OffsiteTargetsForDomain: %v", err)
	}
	if len(dom) != 3 || dom[0].ID != "a" || dom[1].ID != "m" || dom[2].ID != "z" {
		t.Fatalf("OffsiteTargetsForDomain order = [%s, %s, %s], want [a, m, z]", dom[0].ID, dom[1].ID, dom[2].ID)
	}
}

func TestOffsiteTargetCRUD(t *testing.T) {
	db := store.OpenMem(t)
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	r := store.New(db)

	// Upsert with an empty ID assigns one and stamps created_at.
	in := store.OffsiteTarget{
		Domain:               "containers",
		Name:                 "Primary",
		Repo:                 "s3:https://example/containers",
		Immutable:            true,
		Schedule:             "daily 03:00",
		RetentionKeepLast:    7,
		RetentionKeepDaily:   14,
		RetentionKeepWeekly:  8,
		RetentionKeepMonthly: 12,
		RetentionKeepYearly:  4,
		Compression:          "max",
		LimitUpload:          1000,
		LimitDownload:        2000,
		GrowthBudgetGB:       50,
		Enabled:              true,
	}
	got, err := r.UpsertOffsiteTarget(in)
	if err != nil {
		t.Fatalf("UpsertOffsiteTarget: %v", err)
	}
	if got.ID == "" {
		t.Fatal("UpsertOffsiteTarget did not assign an ID")
	}
	if got.CreatedAt == 0 {
		t.Fatal("UpsertOffsiteTarget did not stamp CreatedAt")
	}

	back, ok, err := r.GetOffsiteTarget(got.ID)
	if err != nil || !ok {
		t.Fatalf("GetOffsiteTarget: ok=%v err=%v", ok, err)
	}
	if back.Domain != "containers" || back.Name != "Primary" || back.Repo != in.Repo ||
		!back.Immutable || back.Schedule != "daily 03:00" ||
		back.RetentionKeepLast != 7 || back.RetentionKeepDaily != 14 ||
		back.RetentionKeepWeekly != 8 || back.RetentionKeepMonthly != 12 || back.RetentionKeepYearly != 4 || back.Compression != "max" ||
		back.LimitUpload != 1000 || back.LimitDownload != 2000 ||
		back.GrowthBudgetGB != 50 || !back.Enabled {
		t.Fatalf("GetOffsiteTarget round-trip mismatch: %+v", back)
	}

	// Upsert with the same ID updates in place (no new row).
	back.Repo = "s3:https://example/containers-2"
	back.Enabled = false
	if _, err := r.UpsertOffsiteTarget(back); err != nil {
		t.Fatalf("UpsertOffsiteTarget update: %v", err)
	}
	upd, _, err := r.GetOffsiteTarget(got.ID)
	if err != nil {
		t.Fatal(err)
	}
	if upd.Repo != "s3:https://example/containers-2" || upd.Enabled {
		t.Fatalf("in-place update failed: %+v", upd)
	}

	// List orders by domain, sort_order, created_at.
	if _, err := r.UpsertOffsiteTarget(store.OffsiteTarget{Domain: "vms", Name: "Primary", Repo: "s3:vms", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.UpsertOffsiteTarget(store.OffsiteTarget{Domain: "containers", Name: "Second", Repo: "s3:c2", Enabled: true, SortOrder: 5}); err != nil {
		t.Fatal(err)
	}

	all, err := r.ListOffsiteTargets()
	if err != nil {
		t.Fatalf("ListOffsiteTargets: %v", err)
	}
	if len(all) != 3 {
		t.Fatalf("ListOffsiteTargets len = %d, want 3", len(all))
	}
	// containers (sort_order 0) < containers (sort_order 5) < vms.
	if all[0].Domain != "containers" || all[0].SortOrder != 0 ||
		all[1].Domain != "containers" || all[1].SortOrder != 5 ||
		all[2].Domain != "vms" {
		t.Fatalf("ListOffsiteTargets order wrong: %+v", all)
	}

	dom, err := r.OffsiteTargetsForDomain("containers")
	if err != nil {
		t.Fatalf("OffsiteTargetsForDomain: %v", err)
	}
	if len(dom) != 2 {
		t.Fatalf("OffsiteTargetsForDomain(containers) len = %d, want 2", len(dom))
	}

	// Delete removes it; a second delete is a no-op.
	if err := r.DeleteOffsiteTarget(got.ID); err != nil {
		t.Fatalf("DeleteOffsiteTarget: %v", err)
	}
	if _, ok, _ := r.GetOffsiteTarget(got.ID); ok {
		t.Fatal("target still present after delete")
	}
	if err := r.DeleteOffsiteTarget(got.ID); err != nil {
		t.Fatalf("DeleteOffsiteTarget (missing) should be a no-op: %v", err)
	}

	if _, ok, err := r.GetOffsiteTarget("does-not-exist"); ok || err != nil {
		t.Fatalf("GetOffsiteTarget(missing) = ok:%v err:%v", ok, err)
	}
}

// TestNamedRepoInUseCountsZFSDatasets expects a repository a dataset points at
// to be held: without the refusal the item's next backup would silently land in
// its domain repository and look like a working one.
func TestNamedRepoInUseCountsZFSDatasets(t *testing.T) {
	db := store.OpenMem(t)
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	r := store.New(db)

	repo, err := r.UpsertOffsiteTarget(store.OffsiteTarget{
		Role: store.RoleRepo, Name: "Cold", Repo: "backups/cold", Enabled: true,
	})
	if err != nil {
		t.Fatalf("UpsertOffsiteTarget: %v", err)
	}
	d, err := r.CreateZFSDataset(store.ZFSDataset{Dataset: "cache/appdata", Enabled: true})
	if err != nil {
		t.Fatalf("CreateZFSDataset: %v", err)
	}
	if err := r.SetZFSDatasetRepo(d.ID, repo.ID); err != nil {
		t.Fatalf("SetZFSDatasetRepo: %v", err)
	}

	n, err := r.ItemsUsingNamedRepo(repo.ID)
	if err != nil {
		t.Fatalf("ItemsUsingNamedRepo: %v", err)
	}
	if n != 1 {
		t.Fatalf("in-use count = %d, want the dataset counted", n)
	}
	use, err := r.DeleteNamedRepoIfUnused(repo.ID)
	if err != nil {
		t.Fatalf("DeleteNamedRepoIfUnused: %v", err)
	}
	if use.Items != 1 {
		t.Fatalf("delete saw %d items, want the refusal", use.Items)
	}
	if _, err := r.GetNamedRepo(repo.ID); err != nil {
		t.Fatalf("a refused delete must leave the row in place: %v", err)
	}
	use, err = r.SetNamedRepoLocationIfUnused(repo.ID, "backups/elsewhere", false)
	if err != nil {
		t.Fatalf("SetNamedRepoLocationIfUnused: %v", err)
	}
	if use.Items != 1 {
		t.Fatalf("move saw %d items, want the refusal", use.Items)
	}
}

func TestATargetMovedElsewhereLeavesTheOldPlacesProofBehind(t *testing.T) {
	db := store.OpenMem(t)
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	r := store.New(db)
	primary, err := r.UpsertOffsiteTarget(store.OffsiteTarget{ID: "p", Domain: "files", Name: "A", Repo: "rest:http://a/files", Enabled: true, Immutable: true})
	if err != nil {
		t.Fatal(err)
	}
	extra, err := r.UpsertOffsiteTarget(store.OffsiteTarget{ID: "x", Domain: "files", Name: "X", Repo: "rest:http://x/files", Enabled: true, SortOrder: 1})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"p", "x"} {
		if err := r.RecordTamperTestForTarget("files", id, true, ""); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []store.RestoreDrill{
		{Domain: "files", Source: "offsite", Kind: "dr", At: 100, OK: true},
		{Domain: "files", Source: "offsite", Kind: "subset", At: 100, OK: true},
		{Domain: "files", Source: "offsite:x", Kind: "subset", At: 100, OK: true},
		{Domain: "files", Source: "local", Kind: "subset", At: 100, OK: true},
	} {
		if err := r.AddRestoreDrill(d); err != nil {
			t.Fatal(err)
		}
	}
	drills := func(source string) int {
		t.Helper()
		got, err := r.ListRestoreDrills("files", source, 0)
		if err != nil {
			t.Fatal(err)
		}
		return len(got)
	}

	extra.Name = "Renamed"
	if _, err := r.UpsertOffsiteTarget(extra); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := r.LatestTamperTestForTarget("files", "x"); !found || drills("offsite:x") != 1 {
		t.Fatal("saving a target at its own place dropped its proof")
	}

	primary.Repo = "rest:http://b/files"
	if _, err := r.MoveOffsiteTarget(primary); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := r.LatestTamperTestForTarget("files", "p"); found {
		t.Error("the moved primary kept the tamper test of its old place")
	}
	if n := drills("offsite"); n != 0 {
		t.Errorf("the moved primary kept %d off-site drills of its old place", n)
	}
	if _, found, _ := r.LatestTamperTestForTarget("files", "x"); !found || drills("offsite:x") != 1 || drills("local") != 1 {
		t.Error("moving the primary dropped the proof of another target or of the local copy")
	}

	extra.Repo = "rest:http://y/files"
	if _, err := r.MoveOffsiteTarget(extra); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := r.LatestTamperTestForTarget("files", "x"); found || drills("offsite:x") != 0 {
		t.Error("the moved additional target kept the proof of its old place")
	}
}

func TestSignInPlacesListsCopiesOfOthersOnlyWithASignInOfTheirOwn(t *testing.T) {
	db := store.OpenMem(t)
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	r := store.New(db)
	if _, err := r.UpsertOffsiteTarget(store.OffsiteTarget{Domain: "files", Name: "a", Repo: "rest:https://a"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.SaveDestination(store.OffsiteTarget{Role: store.RoleDestination, Name: "b", Repo: "rest:https://b", CredsRef: "one"}); err != nil {
		t.Fatal(err)
	}
	for _, s := range []store.PullSource{{Name: "c", Repo: "rest:https://c", CredsRef: "two"}, {Name: "d", Repo: "rest:https://d"}} {
		s.MemberID, s.Domain, s.ResticPasswordEnc = "m1", "files", []byte("sealed")
		if _, err := r.CreatePullSource(s); err != nil {
			t.Fatal(err)
		}
	}
	for _, rr := range []store.ReceivedRepo{{Name: "e", Repo: "rest:https://e", CredsRef: "three"}, {Name: "f", Repo: "rest:https://f"}} {
		rr.MemberID, rr.ResticPasswordEnc = "m1", []byte("sealed")
		if _, err := r.CreateReceivedRepo(rr); err != nil {
			t.Fatal(err)
		}
	}
	want := []store.SignInPlace{
		{Repo: "rest:https://a"}, {Repo: "rest:https://b", CredsRef: "one"},
		{Repo: "rest:https://c", CredsRef: "two"}, {Repo: "rest:https://e", CredsRef: "three"},
	}
	if got, err := r.SignInPlaces(); err != nil || !slices.Equal(got, want) {
		t.Errorf("%+v, %v", got, err)
	}
}
