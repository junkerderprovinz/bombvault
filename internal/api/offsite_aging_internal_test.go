package api

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/backup"
	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// photosOnTheNAS is the case copy rules exist for: a file set on a mounted NAS
// set to Local, and twenty older copies of it at B2, which keeps the last seven.
func photosOnTheNAS(t *testing.T, f *placementFixture) store.OffsiteTarget {
	t.Helper()
	b2 := keepLast(t, f, f.target("files", "B2", "b2:bucket:files"), 7)
	nas := f.namedRepo("NAS", "nas")
	f.fileSet("Photos", nas.ID)
	f.rule("files", "fileset:Photos", store.SkipAll)
	f.replicated("files")
	var local, remote []restic.Snapshot
	for i := range 20 {
		id, at := fmt.Sprintf("p%02d", i), int64(1000+i*100)
		local = append(local, snap(id, at, "fileset:Photos"))
		remote = append(remote, copied("c"+id, id, at, "fileset:Photos"))
	}
	f.hold(f.root+"/nas", local...)
	f.hold("b2:bucket:files", remote...)
	return b2
}

func heldAt(t *testing.T, f *placementFixture, loc string) []restic.Snapshot {
	t.Helper()
	f.eng.mu.Lock()
	defer f.eng.mu.Unlock()
	return f.eng.snaps[loc]
}

func TestOlderCopiesAtATargetNothingIsCopiedToAgeOnce(t *testing.T) {
	f := newPlacementFixture(t)
	b2 := photosOnTheNAS(t, f)

	if err := f.svc.ReplicateOffsite(context.Background(), "files"); err != nil {
		t.Fatalf("ReplicateOffsite = %v, want a green pass", err)
	}
	if n := len(heldAt(t, f, "b2:bucket:files")); n != 7 {
		t.Fatalf("B2 holds %d, want the 7 its keep-policy leaves", n)
	}
	if len(f.eng.copies) != 0 {
		t.Fatalf("copied %+v although nothing goes to B2", f.eng.copies)
	}
	var agingOnly int
	if err := f.db.QueryRow(`SELECT aging_only FROM offsite_runs WHERE offsite_target_id = ? AND ok = 1`, b2.ID).Scan(&agingOnly); err != nil || agingOnly != 1 {
		t.Fatalf("B2's run: aging_only=%d err=%v, want one green run that only aged", agingOnly, err)
	}
	if _, found, err := f.st.LatestSuccessfulOffsiteRunForTarget("files", b2.ID); err != nil || found {
		t.Fatalf("an aging run counts as a replication of B2 (found=%v err=%v)", found, err)
	}
	if rows, err := f.st.ItemCopiesFor("files", "fileset:Photos"); err != nil || len(rows) != 1 || rows[0].SnapshotCount != 7 {
		t.Fatalf("ItemCopiesFor = %+v, %v, want the 7 that are left", rows, err)
	}

	f.eng.forgets, f.eng.prunes, f.eng.lists = nil, nil, map[string]int{}
	if err := f.svc.ReplicateOffsite(context.Background(), "files"); err != nil {
		t.Fatal(err)
	}
	if len(f.eng.forgets)+len(f.eng.prunes) != 0 {
		t.Fatalf("the second pass aged again: forgot %+v, pruned %v", f.eng.forgets, f.eng.prunes)
	}
	if n := f.eng.lists["b2:bucket:files"]; n != 1 {
		t.Fatalf("the second pass listed B2 %d times, want once", n)
	}
}

func TestAnAppendOnlyTargetKeepsItsOlderCopies(t *testing.T) {
	f := newPlacementFixture(t)
	b2 := photosOnTheNAS(t, f)
	b2.Immutable = true
	if _, err := f.st.UpsertOffsiteTarget(b2); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.ReplicateOffsite(context.Background(), "files"); err != nil {
		t.Fatal(err)
	}
	if n := len(heldAt(t, f, "b2:bucket:files")); n != 20 || len(f.eng.forgets) != 0 {
		t.Fatalf("an append-only B2 holds %d after %+v, want all 20 and no forget", n, f.eng.forgets)
	}
}

func TestADomainPathNeverCreatedDoesNotStopTheAging(t *testing.T) {
	f := newPlacementFixture(t)
	photosOnTheNAS(t, f)
	if err := os.RemoveAll(f.domainPath("files")); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.ReplicateOffsite(context.Background(), "files"); err != nil {
		t.Fatal(err)
	}
	if n := len(heldAt(t, f, "b2:bucket:files")); n != 7 {
		t.Fatalf("B2 holds %d, want 7", n)
	}
}

func TestATargetHoldingNothingOfTheDomainIsNotOpenedAgain(t *testing.T) {
	f := newPlacementFixture(t)
	f.target("files", "B2", "b2:bucket:files")
	hz := f.target("files", "Hetzner", "sftp:u@box:/files")
	nas := f.namedRepo("NAS", "nas")
	f.fileSet("Photos", nas.ID)
	f.setDefault("files", "", store.SkipAll)
	f.replicated("files")
	f.hold(f.root+"/nas", snap("p1", 100, "fileset:Photos"))
	// Hetzner still holds older copies, so the NAS stays a counted source and the
	// pass reaches its targets.
	f.hold("sftp:u@box:/files", copied("c1", "p1", 100, "fileset:Photos"))
	f.listing("files", hz.ID, 500, copiesRow("fileset:Photos", 1, 100))

	for range 2 {
		if err := f.svc.ReplicateOffsite(context.Background(), "files"); err != nil {
			t.Fatal(err)
		}
	}
	if n := f.eng.lists["b2:bucket:files"]; n != 1 {
		t.Fatalf("B2 was listed %d times, want once: its first listing showed nothing of the domain", n)
	}
	if len(f.eng.copies) != 0 {
		t.Fatalf("copied %+v with the default on Local", f.eng.copies)
	}
}

func TestAMixedDomainAgesEveryNameAtTheTarget(t *testing.T) {
	f := newPlacementFixture(t)
	photosOnTheNAS(t, f)
	f.fileSet("Docs", "")
	var local, remote []restic.Snapshot
	for i := range 20 {
		id, at := fmt.Sprintf("d%02d", i), int64(1000+i*100)
		local = append(local, snap(id, at, "fileset:Docs"))
		remote = append(remote, copied("c"+id, id, at, "fileset:Docs"))
	}
	f.hold(f.domainPath("files"), local...)
	f.hold("b2:bucket:files", append(heldAt(t, f, "b2:bucket:files"), remote...)...)

	if err := f.svc.ReplicateOffsite(context.Background(), "files"); err != nil {
		t.Fatal(err)
	}
	if n := len(heldAt(t, f, "b2:bucket:files")); n != 14 {
		t.Fatalf("B2 holds %d, want 7 of each name", n)
	}
}

func TestAnEmptiedTargetLosesItsRows(t *testing.T) {
	f := newPlacementFixture(t)
	b2 := f.target("files", "B2", "b2:bucket:files")
	nas := f.namedRepo("NAS", "nas")
	f.fileSet("Photos", nas.ID)
	f.rule("files", "fileset:Photos", store.SkipAll)
	f.replicated("files")
	f.listing("files", b2.ID, 500, copiesRow("fileset:Photos", 20, 400))
	f.hold(f.root+"/nas", snap("p1", 100, "fileset:Photos"))

	if err := f.svc.ReplicateOffsite(context.Background(), "files"); err != nil {
		t.Fatal(err)
	}
	if rows, err := f.st.ItemCopiesFor("files", "fileset:Photos"); err != nil || len(rows) != 0 {
		t.Fatalf("ItemCopiesFor = %+v, %v, want nothing after B2 listed empty", rows, err)
	}
}

func TestATargetGettingRealContentAgainIsAgedAgain(t *testing.T) {
	f := newPlacementFixture(t)
	b2 := photosOnTheNAS(t, f)
	// Docs lives at the domain path and copies to Hetzner, not B2, so the
	// domain path is a real read source while the rules still predict
	// nothing of it reaches B2.
	f.target("files", "Hetzner", "sftp:u@box:/files")
	f.fileSet("Docs", "")
	f.rule("files", "fileset:Docs", b2.ID)

	if err := f.svc.ReplicateOffsite(context.Background(), "files"); err != nil {
		t.Fatal(err)
	}
	if obs, found, err := f.st.TargetObservationFor("files", b2.ID); err != nil || !found || obs.AgedAt == 0 {
		t.Fatalf("B2's observation = %+v found=%v err=%v, want an aging mark after the first pass", obs, found, err)
	}

	// An untracked snapshot at the domain path: no file set claims its tag,
	// so the rules still predict B2 as aging-only even though this lands
	// there for real.
	f.hold(f.domainPath("files"), snap("orphan1", 9000, "misc"))
	f.eng.forgets = nil

	if err := f.svc.ReplicateOffsite(context.Background(), "files"); err != nil {
		t.Fatal(err)
	}
	if n := len(heldAt(t, f, "b2:bucket:files")); n != 8 {
		t.Fatalf("B2 holds %d, want the 7 kept photos plus the untracked snapshot", n)
	}
	if len(forgetLines(f, "b2:bucket:files")) == 0 {
		t.Fatal("B2 was not aged although something landed there")
	}
}

func TestATargetCopiedToAgainIsAgedAgainEvenWithNothingNewToSend(t *testing.T) {
	f := newPlacementFixture(t)
	b2 := keepLast(t, f, f.target("files", "B2", "b2:bucket:files"), 5)
	f.fileSet("Docs", "")
	f.rule("files", "fileset:Docs", store.SkipAll)
	f.replicated("files")
	f.hold(f.domainPath("files"), snap("d1", 100, "fileset:Docs"))

	if err := f.svc.ReplicateOffsite(context.Background(), "files"); err != nil {
		t.Fatal(err)
	}
	if obs, found, err := f.st.TargetObservationFor("files", b2.ID); err != nil || !found || obs.AgedAt == 0 {
		t.Fatalf("B2's observation = %+v found=%v err=%v, want an aging mark after the first pass", obs, found, err)
	}

	// B2 already holds a copy of d1 from before the rule change, so ticking
	// Docs back on to it sends nothing new.
	f.hold("b2:bucket:files", copied("c1", "d1", 100, "fileset:Docs"))
	f.rule("files", "fileset:Docs")
	f.eng.forgets = nil

	if err := f.svc.ReplicateOffsite(context.Background(), "files"); err != nil {
		t.Fatal(err)
	}
	if n := len(heldAt(t, f, "b2:bucket:files")); n != 1 {
		t.Fatalf("B2 holds %d, want the one copy it already had and nothing new", n)
	}
	if len(forgetLines(f, "b2:bucket:files")) == 0 {
		t.Fatal("B2 was not aged although its rules changed")
	}
}

func TestChangedRetentionAgesAMarkedTargetAgain(t *testing.T) {
	f := newPlacementFixture(t)
	b2 := photosOnTheNAS(t, f)

	if err := f.svc.ReplicateOffsite(context.Background(), "files"); err != nil {
		t.Fatal(err)
	}
	if n := len(heldAt(t, f, "b2:bucket:files")); n != 7 {
		t.Fatalf("B2 holds %d after the first pass, want 7", n)
	}

	keepLast(t, f, b2, 5)
	if err := f.svc.ReplicateOffsite(context.Background(), "files"); err != nil {
		t.Fatal(err)
	}
	if n := len(heldAt(t, f, "b2:bucket:files")); n != 5 {
		t.Fatalf("B2 holds %d once its keep-policy tightened, want 5", n)
	}
}

// quietScene is plex on the domain path with both of its snapshots already at
// B2, which keeps the last three: a pass finds nothing to send.
func quietScene(t *testing.T) (*placementFixture, store.OffsiteTarget) {
	t.Helper()
	f := newPlacementFixture(t)
	b2 := keepLast(t, f, f.target("containers", "B2", "b2:bucket:containers"), 3)
	f.container("plex", "")
	f.replicated("containers")
	f.hold(f.domainPath("containers"), snap("p1", 100, "container:plex"), snap("p2", 200, "container:plex"))
	f.hold("b2:bucket:containers", copied("b1", "p1", 100, "container:plex"), copied("b2", "p2", 200, "container:plex"))
	return f, b2
}

func TestACopyTargetNothingArrivedAtIsNotAgedAgain(t *testing.T) {
	f, _ := quietScene(t)
	if err := f.svc.ReplicateOffsite(context.Background(), "containers"); err != nil {
		t.Fatal(err)
	}
	if len(f.eng.forgets) == 0 || len(f.eng.prunes) == 0 {
		t.Fatalf("the first pass did not age B2: forgot %+v, pruned %v", f.eng.forgets, f.eng.prunes)
	}
	f.eng.forgets, f.eng.prunes = nil, nil
	if err := f.svc.ReplicateOffsite(context.Background(), "containers"); err != nil {
		t.Fatal(err)
	}
	if len(f.eng.forgets)+len(f.eng.prunes) != 0 {
		t.Fatalf("a pass that sent nothing aged B2 again: forgot %+v, pruned %v", f.eng.forgets, f.eng.prunes)
	}
}

func TestACopyTargetIsAgedWhenItsPolicyWouldForgetWhatItHolds(t *testing.T) {
	f, b2 := quietScene(t)
	b2.RetentionKeepLast, b2.RetentionKeepDaily = 0, 1
	if _, err := f.st.UpsertOffsiteTarget(b2); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.ReplicateOffsite(context.Background(), "containers"); err != nil {
		t.Fatal(err)
	}
	// Another instance leaves a second snapshot of plex on the same day at B2,
	// which the daily rule forgets although nothing was copied there.
	f.hold("b2:bucket:containers", append(heldAt(t, f, "b2:bucket:containers"), snap("x1", 150, "container:plex"))...)
	f.eng.forgets = nil
	if err := f.svc.ReplicateOffsite(context.Background(), "containers"); err != nil {
		t.Fatal(err)
	}
	if len(forgetLines(f, "b2:bucket:containers")) == 0 {
		t.Fatal("B2 was not aged although its keep-daily rule forgets a snapshot it holds")
	}
}

func TestTheOffsiteCopiesOfADiskSetAgeByTheSetsOwnKeepRule(t *testing.T) {
	f := newPlacementFixture(t)
	photosOnTheNAS(t, f)
	set, err := f.st.CreateDiskSet(store.DiskSet{Name: "Laptop", Keep: [5]int{2, 0, 0, 0, 0}, Schedule: "off", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	tag := diskimage.SetTag(set.ID)
	held := heldAt(t, f, "b2:bucket:files")
	for i := range 5 {
		held = append(held, copied(fmt.Sprintf("cd%d", i), fmt.Sprintf("d%d", i), int64(1000+i*100), tag))
	}
	f.hold("b2:bucket:files", held...)

	if err := f.svc.ReplicateOffsite(context.Background(), "files"); err != nil {
		t.Fatal(err)
	}
	var images, photos int
	for _, sn := range heldAt(t, f, "b2:bucket:files") {
		switch {
		case slices.Contains(sn.Tags, tag):
			images++
		case slices.Contains(sn.Tags, "fileset:Photos"):
			photos++
		}
	}
	if images != 2 || photos != 7 {
		t.Fatalf("B2 holds %d images and %d photos, want the 2 the set keeps and the 7 B2 keeps", images, photos)
	}
	for _, c := range f.eng.forgets {
		if slices.Contains(c.Tags, tag) && (len(c.Tags) != 1 || c.Policy.KeepLast != 2) {
			t.Fatalf("the images were aged by %+v, want the set's own rule alone", c)
		}
	}
}

func TestAnotherSectionsTargetLeavesTheImagesToTheSetsRule(t *testing.T) {
	f := newPlacementFixture(t)
	keepLast(t, f, f.target("containers", "B2", "b2:bucket:containers"), 1)
	f.replicated("containers")
	set, err := f.st.CreateDiskSet(store.DiskSet{Name: "Laptop", Keep: [5]int{3, 0, 0, 0, 0}, Schedule: "off", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	tag := diskimage.SetTag(set.ID)
	held := []restic.Snapshot{copied("cn1", "n1", 900, "container:nginx"), copied("cn2", "n2", 950, "container:nginx")}
	for i := range 5 {
		held = append(held, copied(fmt.Sprintf("cd%d", i), fmt.Sprintf("d%d", i), int64(1000+i*100), tag))
	}
	f.hold("b2:bucket:containers", held...)

	if err := f.svc.ReplicateOffsite(context.Background(), "containers"); err != nil {
		t.Fatal(err)
	}
	var images, nginx int
	for _, sn := range heldAt(t, f, "b2:bucket:containers") {
		switch {
		case slices.Contains(sn.Tags, tag):
			images++
		case slices.Contains(sn.Tags, "container:nginx"):
			nginx++
		}
	}
	if images != 3 || nginx != 1 {
		t.Fatalf("B2 holds %d images and %d nginx copies, want the 3 the set keeps and the 1 B2 keeps", images, nginx)
	}
}

// fileModeRuns holds two runs of a file mode image of set at loc: the image
// and the file set each run backed up beside it.
func fileModeRuns(f *placementFixture, setID, loc string) {
	img, files := diskimage.SetTag(setID), diskimage.FilesTag(setID)
	f.hold(loc,
		snap("f0", 990, files, diskimage.RunTag("r0")), snap("i0", 1000, img, backup.BlocksTag, diskimage.RunTag("r0")),
		snap("f1", 1990, files, diskimage.RunTag("r1")), snap("i1", 2000, img, backup.BlocksTag, diskimage.RunTag("r1")),
	)
}

// offsiteRunsAt names the runs the disk snapshots held at loc belong to.
func offsiteRunsAt(t *testing.T, f *placementFixture, loc, tag string) []string {
	t.Helper()
	var runs []string
	for _, sn := range heldAt(t, f, loc) {
		if !slices.Contains(sn.Tags, tag) {
			continue
		}
		for _, tg := range sn.Tags {
			if run, ok := strings.CutPrefix(tg, diskimage.RunTag("")); ok {
				runs = append(runs, run)
			}
		}
	}
	slices.Sort(runs)
	return runs
}

func TestAnOffsiteCopyOfAFileModeImageCarriesItsFileSetsAndAgesThemWithIt(t *testing.T) {
	f := newPlacementFixture(t)
	keepLast(t, f, f.target("files", "B2", "b2:bucket:files"), 7)
	set, err := f.st.CreateDiskSet(store.DiskSet{Name: "Laptop", Keep: [5]int{1, 0, 0, 0, 0}, Schedule: "off", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	fileModeRuns(f, set.ID, f.domainPath("files"))

	if err := f.svc.ReplicateOffsite(context.Background(), "files"); err != nil {
		t.Fatal(err)
	}
	if got := offsiteRunsAt(t, f, "b2:bucket:files", diskimage.SetTag(set.ID)); !slices.Equal(got, []string{"r1"}) {
		t.Errorf("B2 holds the images of runs %v, want r1 alone by the set's keep rule", got)
	}
	if got := offsiteRunsAt(t, f, "b2:bucket:files", diskimage.FilesTag(set.ID)); !slices.Equal(got, []string{"r1"}) {
		t.Errorf("B2 holds the file sets of runs %v, want those of the image it kept", got)
	}
}

func TestTheImagesOfASetOnANamedRepositoryGoOffsiteWithTheirFileSets(t *testing.T) {
	f := newPlacementFixture(t)
	f.target("files", "B2", "b2:bucket:files")
	nas := f.namedRepo("NAS", "nas")
	set, err := f.st.CreateDiskSet(store.DiskSet{Name: "Laptop", Keep: [5]int{5, 0, 0, 0, 0}, Schedule: "off", Enabled: true, Target: locationRepo + ":" + nas.ID})
	if err != nil {
		t.Fatal(err)
	}
	fileModeRuns(f, set.ID, f.root+"/nas")

	if err := f.svc.ReplicateOffsite(context.Background(), "files"); err != nil {
		t.Fatal(err)
	}
	for _, tag := range []string{diskimage.SetTag(set.ID), diskimage.FilesTag(set.ID)} {
		if got := offsiteRunsAt(t, f, "b2:bucket:files", tag); !slices.Equal(got, []string{"r0", "r1"}) {
			t.Errorf("B2 holds %s of runs %v, want both runs", tag, got)
		}
	}
}
