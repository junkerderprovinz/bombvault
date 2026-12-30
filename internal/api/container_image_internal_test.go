package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/dockercli"
	"github.com/junkerderprovinz/bombvault/internal/model"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

const (
	firstBuild  = "sha256:1111"
	secondBuild = "sha256:2222"
	brokenBuild = "sha256:dead"
)

// runFakeImageStream stands in for the image-stream command when restic starts
// the test binary: the archive names the image, and the broken one ends early.
func runFakeImageStream(args []string) int {
	image := args[len(args)-1]
	fmt.Print("archive of " + image)
	if image == brokenBuild {
		return 1
	}
	return 0
}

// builderDocker is a rig host that built every image itself but those named in
// registry, and keeps the archive it was last asked to load.
type builderDocker struct {
	*rigDocker
	registry map[string]bool
	loaded   string
	loadErr  error
}

var _ dockercli.ImageStreamer = (*builderDocker)(nil)

func (d *builderDocker) BuiltHere(_ context.Context, id string) (bool, error) {
	return !d.registry[id], nil
}

func (d *builderDocker) ImageSave(context.Context, string) (io.ReadCloser, error) {
	return nil, errors.New("the helper saves the image, not the service")
}

func (d *builderDocker) ImageLoad(_ context.Context, archive io.Reader) (string, error) {
	if d.loadErr != nil {
		return "", d.loadErr
	}
	b, err := io.ReadAll(archive)
	d.loaded = string(b)
	return strings.TrimPrefix(d.loaded, "archive of "), err
}

// builderRig backs up the container gans, which runs on an image built here,
// into a restic repository.
func builderRig(t *testing.T) (*restoreRig, *builderDocker) {
	t.Helper()
	r := newBackupRig(t)
	d := &builderDocker{rigDocker: r.docker, registry: map[string]bool{}}
	r.svc.docker = d
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	r.svc.dbDumpHelper = self
	r.write(t, map[string]string{"appdata/gans/settings.json": "{}"})
	in := model.Inspect{ID: "id-gans", Name: "/gans", Image: firstBuild, Config: model.Config{Image: "gans:latest"}}
	in.HostConfig.Binds = []string{"/mnt/user/appdata/gans:/config"}
	in.Mounts = []model.Mount{{Type: "bind", Source: "/mnt/user/appdata/gans", Destination: "/config"}}
	r.docker.containers["gans"] = in
	return r, d
}

func (r *restoreRig) runOn(image string) {
	in := r.docker.containers["gans"]
	in.Image = image
	r.docker.containers["gans"] = in
}

func (r *restoreRig) backUpGans(t *testing.T) {
	t.Helper()
	if _, err := r.svc.Backup(context.Background(), "gans"); err != nil {
		t.Fatalf("Backup: %v", err)
	}
}

func imagesIn(snaps []restic.Snapshot) []string {
	var out []string
	for _, sn := range snaps {
		if isImageSnapshot(sn) {
			out = append(out, taggedImage(sn.Tags))
		}
	}
	return out
}

func TestASelfBuiltImageIsSavedAgainOnlyWhenItChanged(t *testing.T) {
	r, _ := builderRig(t)
	for _, step := range []struct {
		image string
		want  []string
	}{
		{firstBuild, []string{firstBuild}},
		{firstBuild, []string{firstBuild}},
		{secondBuild, []string{firstBuild, secondBuild}},
	} {
		r.runOn(step.image)
		r.backUpGans(t)
		if got := imagesIn(r.snapshotsOf(t, "containers")); !slices.Equal(got, step.want) {
			t.Fatalf("after a backup on %s the repository holds the images %v, want %v", step.image, got, step.want)
		}
	}
}

func TestAnImageFromARegistryIsNotSaved(t *testing.T) {
	r, d := builderRig(t)
	d.registry[firstBuild] = true
	r.backUpGans(t)
	if got := imagesIn(r.snapshotsOf(t, "containers")); len(got) != 0 {
		t.Fatalf("saved %v", got)
	}
}

func TestAnImageThatCannotBeSavedLeavesTheBackupGreenWithANote(t *testing.T) {
	r, _ := builderRig(t)
	r.runOn(brokenBuild)
	r.backUpGans(t)

	tg, err := r.st.GetTargetByContainer("gans")
	if err != nil {
		t.Fatal(err)
	}
	if run := r.lastRun(t, tg.ID, "backup"); run.Status != "success" || !strings.Contains(run.Error, store.NoteImageNotSaved) {
		t.Fatalf("run = %s %q, want a success that names the image", run.Status, run.Error)
	}
	if got := imagesIn(r.snapshotsOf(t, "containers")); len(got) != 0 {
		t.Fatalf("half an image stayed: %v", got)
	}
}

func TestASavedImageLoadsFromTheRepository(t *testing.T) {
	r, d := builderRig(t)
	r.backUpGans(t)
	settings, err := r.st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	repo, err := r.svc.repoFor(settings, "containers", "local")
	if err != nil {
		t.Fatal(err)
	}
	load := r.svc.imageLoader(repo, r.svc.repoModeFor(settings, "containers", "local", repo))

	id, err := load(context.Background(), firstBuild)
	if err != nil || id != firstBuild || d.loaded != "archive of "+firstBuild {
		t.Fatalf("load = %q, %v with the archive %q", id, err, d.loaded)
	}
	if id, err := load(context.Background(), secondBuild); id != "" || err != nil {
		t.Fatalf("load of an image nobody saved = %q, %v", id, err)
	}
	d.loadErr = errors.New("no space left on device")
	if _, err := load(context.Background(), firstBuild); !errors.Is(err, d.loadErr) {
		t.Fatalf("load = %v, want what Docker said", err)
	}
}

// partialEngine makes a snapshot of half the image, as restic does when it
// could not read all of its input.
type partialEngine struct{ *placementEngine }

func (e partialEngine) BackupFromCommand(_ context.Context, repo, _ string, tags, _ []string, _ restic.Mode) (restic.Summary, []string, error) {
	e.hold(repo, snap("half", 100, tags...))
	return restic.Summary{}, nil, &restic.CommandSnapshotPartialError{SnapshotID: "half"}
}

func (e *placementEngine) hold(repo string, sn restic.Snapshot) {
	e.mu.Lock()
	defer e.mu.Unlock()
	repo = filepath.ToSlash(repo)
	e.snaps[repo] = append(e.snaps[repo], sn)
}

func TestASnapshotOfHalfAnImageIsRemoved(t *testing.T) {
	f := newPlacementFixture(t)
	f.container("gans", "")
	home := f.domainPath("containers")
	err := imageBackup{svc: f.svc, engine: partialEngine{f.eng}, repo: home, container: "gans", image: firstBuild}.save(context.Background())
	if err == nil {
		t.Fatal("half an image counted as saved")
	}
	if got := f.held(home); len(got) != 0 {
		t.Fatalf("held = %v, want nothing", got)
	}
}

func imageSnap(id string, at int64, container, image string) restic.Snapshot {
	return snap(id, at, imageIdentityPrefix+container, "p1", imageTagPrefix+image)
}

func ranOn(id string, at int64, container, image string) restic.Snapshot {
	return snap(id, at, "container:"+container, "p1", imageTagPrefix+image)
}

func TestAnImageStaysAsLongAsABackupRanOnIt(t *testing.T) {
	for _, tc := range []struct {
		name  string
		snaps []restic.Snapshot
		want  []string
	}{
		{"every image is in use", []restic.Snapshot{
			imageSnap("i1", 100, "gans", firstBuild), ranOn("a1", 101, "gans", firstBuild),
			imageSnap("i2", 200, "gans", secondBuild), ranOn("a2", 201, "gans", secondBuild)}, nil},
		{"the last backup on the first image is gone", []restic.Snapshot{
			imageSnap("i1", 100, "gans", firstBuild),
			imageSnap("i2", 200, "gans", secondBuild), ranOn("a2", 201, "gans", secondBuild)}, []string{"i1"}},
		{"the container runs on a registry image", []restic.Snapshot{
			imageSnap("i1", 100, "gans", firstBuild), ranOn("a2", 201, "gans", "sha256:hub")}, []string{"i1"}},
		{"the backup the image was saved for is still running", []restic.Snapshot{
			ranOn("a1", 101, "gans", "sha256:hub"), imageSnap("i1", 200, "gans", firstBuild)}, nil},
		{"another container ran on it", []restic.Snapshot{
			imageSnap("i1", 100, "gans", firstBuild), ranOn("a2", 201, "gans", secondBuild),
			ranOn("b1", 202, "ente", firstBuild)}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := snapshotIDs(unneededImages(tc.snaps)); !slices.Equal(got, tc.want) {
				t.Errorf("unneeded = %v, want %v", got, tc.want)
			}
		})
	}
}

// twoBuilds is a history over two images, the first of which only the oldest
// backup ran on.
func twoBuilds() []restic.Snapshot {
	return []restic.Snapshot{
		imageSnap("i1", 100, "gans", firstBuild), ranOn("a1", 101, "gans", firstBuild),
		imageSnap("i2", 200, "gans", secondBuild), ranOn("a2", 201, "gans", secondBuild),
		ranOn("a3", 301, "gans", secondBuild),
	}
}

func TestAPruneRemovesTheImageWithItsLastBackup(t *testing.T) {
	for _, tc := range []struct {
		name string
		keep int
		want []string
	}{
		{"both backups on the second image stay", 2, []string{"i2", "a2", "a3"}},
		{"the oldest backup stays", 3, []string{"i1", "a1", "i2", "a2", "a3"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newPlacementFixture(t)
			withOwnRetention(t, f.st, tc.keep, nil)
			home := f.domainPath("containers")
			f.hold(home, twoBuilds()...)
			if _, err := f.svc.pruneDomain(context.Background(), "containers", "local", nil, false); err != nil {
				t.Fatal(err)
			}
			if got := f.held(home); !slices.Equal(got, tc.want) {
				t.Fatalf("held = %v, want %v", got, tc.want)
			}
			for _, c := range f.eng.forgets {
				if !slices.Equal(c.Tags, []string{"container:gans"}) {
					t.Errorf("a policy aged %v", c.Tags)
				}
			}
		})
	}
}

func TestAPruneWithoutAPolicyRemovesImagesNothingNeeds(t *testing.T) {
	f := newPlacementFixture(t)
	withOwnRetention(t, f.st, 0, nil)
	home := f.domainPath("containers")
	f.hold(home, twoBuilds()[2:]...)
	f.eng.hold(home, imageSnap("i1", 100, "gans", firstBuild))
	if _, err := f.svc.pruneDomain(context.Background(), "containers", "local", nil, false); err != nil {
		t.Fatal(err)
	}
	if got := f.held(home); !slices.Equal(got, []string{"i2", "a2", "a3"}) {
		t.Fatalf("held = %v, want the first image gone", got)
	}
}

// Without an identity to age by, a policy would run over the whole repository
// and keep only the newest image.
func TestAPolicyNeverRunsOverARepositoryThatHoldsOnlyImages(t *testing.T) {
	f := newPlacementFixture(t)
	withOwnRetention(t, f.st, 1, nil)
	home := f.domainPath("containers")
	f.hold(home, imageSnap("i1", 100, "gans", firstBuild), imageSnap("i2", 100, "ente", secondBuild))
	if _, err := f.svc.pruneDomain(context.Background(), "containers", "local", nil, false); err != nil {
		t.Fatal(err)
	}
	if len(f.eng.forgets) != 0 || len(f.held(home)) != 2 {
		t.Fatalf("forgets = %+v, held = %v", f.eng.forgets, f.held(home))
	}
}

func TestTheOwnerOfASharedRepositoryAgesImagesWithTheirBackups(t *testing.T) {
	at := func(sn restic.Snapshot, host string) restic.Snapshot {
		sn.Hostname = host
		return sn
	}
	eng := &upkeepEngine{}
	for _, sn := range twoBuilds() {
		eng.snaps = append(eng.snaps, at(sn, towerHost))
	}
	eng.snaps = append(eng.snaps, at(imageSnap("c1", 100, "gans", firstBuild), cubeHost), at(ranOn("c2", 101, "gans", firstBuild), cubeHost))
	s := upkeepService(t, eng)
	forgetPass(t, s, holdSharedRepo(t, s, tower, cube), &fakeMembers{})
	if got := eng.left(); !slices.Equal(got, []string{"a3", "c1", "c2", "i2"}) {
		t.Fatalf("left %v, want each server's newest backup with its image", got)
	}
}

func TestAnImageTravelsWithItsContainersBackups(t *testing.T) {
	const b2 = "b2:bucket:containers"
	f := newPlacementFixture(t)
	keepLast(t, f, f.target("containers", "B2", b2), 1)
	f.replicated("containers")
	f.rule("containers", "container:plex", store.SkipAll)
	f.hold(f.domainPath("containers"), append(twoBuilds(),
		imageSnap("p1", 100, "plex", "sha256:3333"), ranOn("p2", 101, "plex", "sha256:3333"))...)

	if err := f.svc.ReplicateOffsite(context.Background(), "containers"); err != nil {
		t.Fatal(err)
	}
	if got := f.held(b2); !slices.Equal(got, []string{copyID(b2, "i2"), copyID(b2, "a3")}) {
		t.Fatalf("B2 holds %v after copies %+v, want the newest backup and its image", got, f.eng.copies)
	}

	f.eng.copies = nil
	if err := f.svc.ReplicateOffsite(context.Background(), "containers"); err != nil {
		t.Fatal(err)
	}
	if got := f.held(b2); len(got) != 2 {
		t.Fatalf("B2 holds %v after a second pass", got)
	}
	for _, c := range f.eng.copies {
		if len(c.IDs) > 0 {
			t.Errorf("the second pass copied %v again", c.IDs)
		}
	}
}

func TestASavedImageCountsAsNoBackup(t *testing.T) {
	ctx := context.Background()
	f, _, b2 := declinedVaultwarden(t)
	home := f.domainPath("containers")
	f.eng.hold(home, imageSnap("i1", 1_758_000_000, "vaultwarden", firstBuild))
	f.eng.hold("b2:bucket:containers", copied("j1", "i1", 1_758_000_000, imageIdentityPrefix+"vaultwarden", "p1", imageTagPrefix+firstBuild))
	f.eng.hold("b2:bucket:containers", imageSnap("j2", 1_758_000_000, "vaultwarden", secondBuild))

	tl, err := f.svc.Timeline(ctx, "containers", "vaultwarden")
	if err != nil {
		t.Fatal(err)
	}
	if got := rowKeys(tl.Rows); !slices.Equal(got, []string{"a1"}) {
		t.Errorf("timeline = %v, want the backup alone", got)
	}

	places := placesOf(t, f.do("GET", vaultwardenRemoval, nil))
	if places["local"]["count"] != float64(2) || places[offsiteSourcePrefix+b2.ID]["count"] != float64(2) {
		t.Errorf("removal counts = %v, want two each", places)
	}
	if got := onlyThereIDs(f.do("GET", removalPath(b2.ID), nil)); !slices.Equal(got, []string{"b9"}) {
		t.Errorf("only at B2 = %v, want the backup alone", got)
	}

	owners, err := f.svc.ownerContextFor("containers")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range owners.itemCopies(f.eng.snaps["b2:bucket:containers"]) {
		if row.Identity == "container:vaultwarden" && row.SnapshotCount != 2 {
			t.Errorf("B2 is seen to hold %d backups, want 2", row.SnapshotCount)
		}
	}
	if got := receiverDeadManSourcesOf(f.eng.snaps[home]); len(got) != 2 {
		t.Errorf("watched for silence: %+v, want the two containers", got)
	}

	if err := f.svc.CollectStats(ctx, "containers", "local"); err != nil {
		t.Fatal(err)
	}
	stats, err := f.st.ListRepoStats("containers", "local", 0)
	if err != nil || len(stats) == 0 || stats[len(stats)-1].Snapshots != 3 {
		t.Errorf("stats = %+v, %v, want 3 backups", stats, err)
	}
}

func TestRemovingEverywhereTakesTheImagesAlong(t *testing.T) {
	f, _, b2 := declinedVaultwarden(t)
	home := f.domainPath("containers")
	f.eng.hold(home, imageSnap("i1", 1_758_000_000, "vaultwarden", firstBuild))
	f.eng.hold("b2:bucket:containers", imageSnap("j1", 1_758_000_000, "vaultwarden", firstBuild))

	res := resultsOf(t, f.do("DELETE", vaultwardenRemoval, map[string]any{
		"typedName": "vaultwarden",
		"places":    []string{"local", offsiteSourcePrefix + b2.ID},
	}))
	if res["local"]["deleted"] != float64(2) || res[offsiteSourcePrefix+b2.ID]["deleted"] != float64(2) {
		t.Errorf("results = %v, want two backups at each place", res)
	}
	if got := f.held(home); !slices.Equal(got, []string{"x1"}) {
		t.Errorf("home holds %v, want nginx alone", got)
	}
	if got := f.held("b2:bucket:containers"); !slices.Equal(got, []string{"c1"}) {
		t.Errorf("B2 holds %v, want nginx alone", got)
	}
}

func TestDeletingAllBackupsOfAContainerDeletesItsImages(t *testing.T) {
	f := newPlacementFixture(t)
	f.container("gans", "")
	home := f.domainPath("containers")
	f.hold(home, append(twoBuilds(), imageSnap("p1", 100, "plex", "sha256:3333"))...)
	if err := f.svc.DeleteBackups(context.Background(), "gans", ""); err != nil {
		t.Fatal(err)
	}
	if got := f.held(home); !slices.Equal(got, []string{"p1"}) {
		t.Fatalf("held = %v, want the other container's image alone", got)
	}
}

func TestErasingADestinationTakesTheImagesWithoutCountingThem(t *testing.T) {
	f := newPlacementFixture(t)
	f.signIn()
	box := f.destination("Box", boxRepo)
	f.tickDestination(box, "containers")
	at := boxRepo + "/containers"
	f.hold(at, append(twoBuilds(), snap("hand", 80))...)

	got := f.erasurePreview(box)
	if got.Backups != 3 || got.Entries != 1 || got.BackupsOnlyThere != 3 {
		t.Fatalf("totals = %d backups, %d entries, %d only there, want 3, 1 and 3", got.Backups, got.Entries, got.BackupsOnlyThere)
	}
	if res := f.erase(box, got.Removal, "container:gans"); res["ok"] != true {
		t.Fatalf("erase = %v", res)
	}
	f.waitForErasure("containers")
	if left := f.held(at); !slices.Equal(left, []string{"hand"}) {
		t.Fatalf("left = %v, want the snapshot written by hand", left)
	}
}

func TestAContainersBackupWithAnImageTagAddedByHandStaysABackup(t *testing.T) {
	sn := ranOn("a1", 100, "gans", firstBuild)
	sn.Tags = append(sn.Tags, "image:mine")
	if isImageSnapshot(sn) {
		t.Fatal("the backup counts as an image")
	}
	if _, err := sanitizeTags([]string{"image:mine"}); err == nil {
		t.Fatal("a tag that starts like a saved image's was accepted")
	}
}
