package store_test

import (
	"errors"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

func sharedRepoStore(t *testing.T) *store.Repo {
	t.Helper()
	db := store.OpenMem(t)
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	return store.New(db)
}

func TestASharedRepositoryIsFoundAtItsLocationWithItsMembers(t *testing.T) {
	r := sharedRepoStore(t)
	saved, err := r.PutSharedRepo(store.SharedRepo{
		Repo:  "rest:http://nas:8001/shared",
		Owner: "nas-id",
		Members: []store.SharedMember{
			{Host: "bv-0123456789ab", Instance: "tower-id", Name: "Tower"},
			{Host: "bv-ba9876543210", Instance: "cube-id", Name: "Cube"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved.ID == "" || saved.CreatedAt == 0 {
		t.Fatalf("saved = %+v, want an id and a creation time", saved)
	}

	got, ok, err := r.SharedRepoAt("rest:http://nas:8001/shared")
	if err != nil || !ok {
		t.Fatalf("SharedRepoAt: ok %v, err %v", ok, err)
	}
	if got.ID != saved.ID || got.Owner != "nas-id" || len(got.Members) != 2 || got.Members[1] != saved.Members[1] {
		t.Fatalf("read back %+v, want %+v", got, saved)
	}
	if _, ok, err := r.SharedRepoAt("rest:http://nas:8000/tower"); err != nil || ok {
		t.Fatalf("a location of no shared repository: ok %v, err %v", ok, err)
	}
}

func TestSavingASharedRepositoryAgainReplacesItsMembers(t *testing.T) {
	r := sharedRepoStore(t)
	sr, err := r.PutSharedRepo(store.SharedRepo{Repo: "/mnt/user/shared", Owner: "nas-id",
		Members: []store.SharedMember{{Host: "bv-0123456789ab", Instance: "tower-id"}}})
	if err != nil {
		t.Fatal(err)
	}
	sr.Members = []store.SharedMember{{Host: "bv-ba9876543210", Instance: "cube-id"}}
	if _, err := r.PutSharedRepo(sr); err != nil {
		t.Fatal(err)
	}
	all, err := r.ListSharedRepos()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 1 || len(all[0].Members) != 1 || all[0].Members[0].Host != "bv-ba9876543210" {
		t.Fatalf("listed %+v, want the one repository with the new member alone", all)
	}
}

// Two servers with the same backup key derive the same host, and their
// snapshots could not be told apart in the repository.
func TestASharedRepositoryRefusesAHostTwice(t *testing.T) {
	r := sharedRepoStore(t)
	_, err := r.PutSharedRepo(store.SharedRepo{Repo: "/mnt/user/shared", Owner: "nas-id", Members: []store.SharedMember{
		{Host: "bv-0123456789ab", Instance: "tower-id"},
		{Host: "bv-0123456789ab", Instance: "copy-id"},
	}})
	if !errors.Is(err, store.ErrSharedHostTaken) {
		t.Fatalf("err = %v, want ErrSharedHostTaken", err)
	}
	if all, _ := r.ListSharedRepos(); len(all) != 0 {
		t.Fatalf("a refused save wrote %+v", all)
	}
}

func TestASharedRepositoryNeedsALocationAndAnOwner(t *testing.T) {
	r := sharedRepoStore(t)
	for _, sr := range []store.SharedRepo{{Repo: " ", Owner: "nas-id"}, {Repo: "/mnt/user/shared"}} {
		if _, err := r.PutSharedRepo(sr); !errors.Is(err, store.ErrIncompleteSharedRepo) {
			t.Errorf("%+v: err = %v, want ErrIncompleteSharedRepo", sr, err)
		}
	}
}

func TestDeletingASharedRepositoryTakesItsMembersAlong(t *testing.T) {
	r := sharedRepoStore(t)
	sr, err := r.PutSharedRepo(store.SharedRepo{Repo: "/mnt/user/shared", Owner: "nas-id",
		Members: []store.SharedMember{{Host: "bv-0123456789ab", Instance: "tower-id"}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.DeleteSharedRepo(sr.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := r.SharedRepoAt("/mnt/user/shared"); err != nil || ok {
		t.Fatalf("after delete: ok %v, err %v", ok, err)
	}
	// The same location can be set up anew, members and all.
	if _, err := r.PutSharedRepo(store.SharedRepo{Repo: "/mnt/user/shared", Owner: "nas-id",
		Members: []store.SharedMember{{Host: "bv-0123456789ab", Instance: "tower-id"}}}); err != nil {
		t.Fatal(err)
	}
}

func TestTheServerNamedAsOwnerHoldsASharedRepository(t *testing.T) {
	sr := store.SharedRepo{Repo: "/mnt/user/shared", Owner: "nas-id"}
	if got := sr.Sharing("nas-id"); got != restic.SharingOwner {
		t.Errorf("on the owner: %v, want SharingOwner", got)
	}
	if got := sr.Sharing("tower-id"); got != restic.SharingMember {
		t.Errorf("on another server: %v, want SharingMember", got)
	}
}

func TestASharedRepositoryHandedOverMovesWithTheTargetsAndJoinsThatReachIt(t *testing.T) {
	r := sharedRepoStore(t)
	const from, to = "rest:http://nas:8001/shared", "rest:http://cube:8001/shared"
	sr, err := r.PutSharedRepo(store.SharedRepo{Repo: from, Owner: "nas-id",
		Members: []store.SharedMember{{Host: "bv-0123456789ab", Instance: "tower-id", Name: "Tower"}}})
	if err != nil {
		t.Fatal(err)
	}
	there, err := r.CreateOffsiteTarget(store.OffsiteTarget{Domain: "containers", Name: "Shared with nas", Repo: from, CredsRef: "set-1", Immutable: true, Enabled: true, Compression: "max"})
	if err != nil {
		t.Fatal(err)
	}
	elsewhere, err := r.CreateOffsiteTarget(store.OffsiteTarget{Domain: "containers", Name: "Cloud", Repo: "s3:s3.example.com/bucket"})
	if err != nil {
		t.Fatal(err)
	}
	for _, j := range []store.SharedJoin{
		{Direction: store.SharedJoinOut, MemberID: "nas-id", State: store.SharedJoinJoined, Repo: from},
		{Direction: store.SharedJoinOut, MemberID: "attic-id", State: store.SharedJoinJoined, Repo: "rest:http://attic:8001/shared"},
	} {
		if err := r.SaveSharedJoin(j); err != nil {
			t.Fatal(err)
		}
	}

	if err := r.HandOverSharedRepo(sr.ID, "cube-id", "Cube", to); err != nil {
		t.Fatal(err)
	}

	got, ok, err := r.SharedRepoAt(to)
	if err != nil || !ok || got.ID != sr.ID || got.Owner != "cube-id" || len(got.Members) != 1 {
		t.Fatalf("at the new location: %+v, %v, %v; want the same repository held by cube with its members", got, ok, err)
	}
	if _, ok, _ := r.SharedRepoAt(from); ok {
		t.Error("the repository is still at the old location")
	}
	targets, err := r.ListOffsiteTargets()
	if err != nil {
		t.Fatal(err)
	}
	for _, tg := range targets {
		switch tg.ID {
		case there.ID:
			if tg.Repo != to || tg.CredsRef != "set-1" || !tg.Immutable || !tg.Enabled || tg.Compression != "max" || tg.Name != "Shared with nas" {
				t.Errorf("the shared target is %+v, want it at %s with its settings", tg, to)
			}
		case elsewhere.ID:
			if tg.Repo != elsewhere.Repo {
				t.Errorf("a target elsewhere moved to %s", tg.Repo)
			}
		}
	}
	if j, ok, _ := r.GetSharedJoin(store.SharedJoinOut, "cube-id"); !ok || j.Repo != to || j.MemberName != "Cube" || j.State != store.SharedJoinJoined {
		t.Errorf("the join is %+v, want it with cube at %s", j, to)
	}
	if _, ok, _ := r.GetSharedJoin(store.SharedJoinOut, "nas-id"); ok {
		t.Error("the join is still with nas")
	}
	if j, _, _ := r.GetSharedJoin(store.SharedJoinOut, "attic-id"); j.Repo != "rest:http://attic:8001/shared" {
		t.Errorf("another join moved to %s", j.Repo)
	}
}

func TestASharedRepositoryHandedOverInPlaceTakesItsJoinAlong(t *testing.T) {
	r := sharedRepoStore(t)
	const at = "rest:http://nas:8001/shared"
	sr, err := r.PutSharedRepo(store.SharedRepo{Repo: at, Owner: "nas-id"})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.SaveSharedJoin(store.SharedJoin{Direction: store.SharedJoinOut, MemberID: "nas-id", MemberName: "Nas", Host: "bv-0123456789ab", State: store.SharedJoinJoined, Repo: at, User: "tower", LoginEnc: []byte("sealed")}); err != nil {
		t.Fatal(err)
	}

	if err := r.HandOverSharedRepo(sr.ID, "cube-id", "Cube", ""); err != nil {
		t.Fatal(err)
	}

	if got, ok, _ := r.SharedRepoAt(at); !ok || got.Owner != "cube-id" {
		t.Errorf("the repository is %+v, want it held by cube where it was", got)
	}
	j, ok, err := r.GetSharedJoin(store.SharedJoinOut, "cube-id")
	if err != nil || !ok || j.Repo != at || j.User != "tower" || string(j.LoginEnc) != "sealed" || j.Host != "bv-0123456789ab" {
		t.Errorf("the join is %+v (%v, %v), want it with cube and its login kept", j, ok, err)
	}
	if _, ok, _ := r.GetSharedJoin(store.SharedJoinOut, "nas-id"); ok {
		t.Error("the join is still with nas")
	}
}

func TestGivingUpASharedRepositoryTakesItsServerTargetsAndJoinsAlong(t *testing.T) {
	r := sharedRepoStore(t)
	sr, err := r.PutSharedRepo(store.SharedRepo{Repo: "shared/shared", Owner: "nas-id", Members: []store.SharedMember{{Host: "bv-0123456789ab", Instance: "tower-id", Name: "Tower"}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.SaveSharedRepoServer(store.SharedRepoServer{ContainerName: "rest-server-shared", Folder: "shared", Repo: sr.Repo}); err != nil {
		t.Fatal(err)
	}
	primary := store.SeedFieldTarget(t, r, "vms", sr.Repo)
	beside := store.SeedOffsiteTarget(t, r, "containers", sr.Repo)
	b2 := store.SeedOffsiteTarget(t, r, "containers", "b2:bucket")
	store.SeedCopyRule(t, r, "containers", "container:nginx", beside.ID, b2.ID)
	for _, j := range []store.SharedJoin{
		{Direction: store.SharedJoinIn, MemberID: "tower-id", State: store.SharedJoinJoined, User: "tower"},
		{Direction: store.SharedJoinIn, MemberID: "attic-id", State: store.SharedJoinRefused},
		{Direction: store.SharedJoinOut, MemberID: "cube-id", State: store.SharedJoinJoined},
	} {
		if err := r.SaveSharedJoin(j); err != nil {
			t.Fatal(err)
		}
	}

	var cleared []string
	at := func(t store.OffsiteTarget) bool { return t.Repo == sr.Repo }
	toTell := []store.SharedJoin{{Direction: store.SharedJoinIn, MemberID: "tower-id", State: store.SharedJoinRemoved}}
	if err := r.GiveUpSharedRepo(sr.ID, at, toTell, func(_ *store.Settings, primaries []string) { cleared = primaries }); err != nil {
		t.Fatal(err)
	}

	if _, ok, err := r.GetSharedRepoServer(); err != nil || ok {
		t.Errorf("the server is still noted down: %v, %v", ok, err)
	}
	if all, err := r.ListSharedRepos(); err != nil || len(all) != 0 {
		t.Errorf("shared repositories %+v, %v; want none", all, err)
	}
	targets, err := r.ListOffsiteTargets()
	if err != nil || len(targets) != 1 || targets[0].ID != b2.ID {
		t.Errorf("targets %+v, %v; want B2 alone", targets, err)
	}
	if len(cleared) != 1 || cleared[0] != primary.Domain {
		t.Errorf("cleared the off-site field of %v, want vms", cleared)
	}
	if skip, _ := store.RuleSkip(t, r, "containers", "container:nginx"); len(skip) != 1 || skip[0] != b2.ID {
		t.Errorf("nginx skips %v, want B2 alone", skip)
	}
	in, err := r.ListSharedJoins(store.SharedJoinIn)
	if err != nil || len(in) != 1 || in[0].MemberID != "tower-id" || in[0].State != store.SharedJoinRemoved || in[0].User != "" {
		t.Errorf("joins %+v, %v; want tower alone, without a login", in, err)
	}
	if out, err := r.ListSharedJoins(store.SharedJoinOut); err != nil || len(out) != 1 {
		t.Errorf("own joins %+v, %v; want the one with cube untouched", out, err)
	}
}

func TestGivingUpLeavesADirectRepositoryAnEntryBacksUpTo(t *testing.T) {
	r := sharedRepoStore(t)
	sr, err := r.PutSharedRepo(store.SharedRepo{Repo: "shared/shared", Owner: "nas-id"})
	if err != nil {
		t.Fatal(err)
	}
	tg := store.SeedOffsiteTarget(t, r, "containers", sr.Repo)
	direct := store.SeedCompanion(t, r, tg)
	store.SeedDefault(t, r, "containers", direct.ID)

	at := func(t store.OffsiteTarget) bool { return t.Repo == sr.Repo }
	if err := r.GiveUpSharedRepo(sr.ID, at, nil, func(*store.Settings, []string) {}); err != nil {
		t.Fatal(err)
	}
	got, err := r.GetNamedRepo(direct.ID)
	if err != nil || got.CompanionOf != "" {
		t.Fatalf("direct repository %+v, %v; want it kept as a named one", got, err)
	}
}
