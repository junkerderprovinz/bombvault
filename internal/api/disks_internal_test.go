package api

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"encoding/binary"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/backup"
	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/diskimagetest"
	"github.com/junkerderprovinz/bombvault/internal/platform"
	"github.com/junkerderprovinz/bombvault/internal/restic"
)

// writableImages is an image source that also opens its images as restore
// targets, as a source over real disks does for every disk but the system's.
type writableImages struct {
	diskimage.ImageSource
}

func (s writableImages) OpenTarget(_ context.Context, id diskimage.Identity) (diskimage.Target, error) {
	for _, img := range s.Images {
		if img.Identity.Serial == id.Serial {
			return diskimage.CreateImageTarget(img.Path, id)
		}
	}
	return nil, errDiskTargetGone
}

// listedRepo is an in-memory image repository whose snapshots the fixture's
// restic fake lists too, as one restic repository would.
type listedRepo struct {
	*diskimagetest.Repo
	eng *placementEngine
	at  string
}

func (r listedRepo) Backup(ctx context.Context, dir, parent string, tags []string) (backup.BlockBackup, error) {
	b, err := r.Repo.Backup(ctx, dir, parent, tags)
	if err == nil {
		r.eng.mu.Lock()
		r.eng.snaps[r.at] = append(r.eng.snaps[r.at], restic.Snapshot{
			ID: b.Summary.SnapshotID, Time: time.Now().UTC().Format(time.RFC3339Nano), Tags: slices.Clone(tags),
		})
		r.eng.mu.Unlock()
	}
	return b, err
}

func (r listedRepo) Forget(ctx context.Context, ids []string) error {
	r.eng.mu.Lock()
	r.eng.snaps[r.at] = slices.DeleteFunc(r.eng.snaps[r.at], func(s restic.Snapshot) bool { return slices.Contains(ids, s.ID) })
	r.eng.mu.Unlock()
	return r.Repo.Forget(ctx, ids)
}

type diskFixture struct {
	*placementFixture
	src, dst string
	repo     *diskimagetest.Repo
}

func newDiskFixture(t *testing.T) diskFixture {
	t.Helper()
	f := newPlacementFixture(t)
	f.svc.SetPlatform(platform.Desktop{})
	dir := t.TempDir()
	src, dst, small := filepath.Join(dir, "src.img"), filepath.Join(dir, "dst.img"), filepath.Join(dir, "small.img")
	data := make([]byte, 1<<20)
	_, _ = rand.Read(data)
	for path, b := range map[string][]byte{src: data, dst: make([]byte, 2<<20), small: make([]byte, 512<<10)} {
		if err := os.WriteFile(path, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	f.svc.SetDiskSource(writableImages{diskimage.ImageSource{Images: []diskimage.ImageFile{
		{Path: src, Identity: diskimage.Identity{Serial: "SRC1", Model: "Disk A"}},
		{Path: dst, Identity: diskimage.Identity{Serial: "DST1", Model: "Disk B"}},
		{Path: small, Identity: diskimage.Identity{Serial: "SMALL1", Model: "Disk C"}},
	}}})
	repo := diskimagetest.NewRepo()
	f.svc.disks.openRepo = func(_ ResticEngine, at string, _ restic.Mode) diskimage.Repo {
		return listedRepo{Repo: repo, eng: f.eng, at: filepath.ToSlash(at)}
	}
	return diskFixture{placementFixture: f, src: src, dst: dst, repo: repo}
}

func (f diskFixture) createSet() string {
	f.t.Helper()
	res := f.do(http.MethodPost, "/api/disks/sets", map[string]any{"name": "system", "disks": []string{"SRC1"}})
	set, _ := res["set"].(map[string]any)
	if res["ok"] != true || set == nil {
		f.t.Fatalf("create set = %v", res)
	}
	return set["id"].(string)
}

func TestTheDiskSectionListsTheAttachedDisks(t *testing.T) {
	f := newDiskFixture(t)
	res := f.do(http.MethodGet, "/api/disks", nil)
	var ids []string
	for _, d := range res["disks"].([]any) {
		ids = append(ids, d.(map[string]any)["id"].(string))
	}
	if !slices.Equal(ids, []string{"SRC1", "DST1", "SMALL1"}) {
		t.Errorf("disks = %v", res)
	}
}

// refusingSource is a disk reader that lends its disks to no one, as the
// imager service answers a user who is no administrator.
type refusingSource struct{ diskimage.ImageSource }

func (refusingSource) List(context.Context) ([]diskimage.Identity, error) {
	return nil, diskimage.ErrNotAllowed
}

func TestADiskReaderThatRefusesTheUserGivesTheAdminsOnlyReason(t *testing.T) {
	f := newDiskFixture(t)
	f.svc.SetDiskSource(refusingSource{})
	res := f.do(http.MethodGet, "/api/disks", nil)
	if res["ok"] == true || res["reason"] != "admins-only" {
		t.Errorf("disks = %v, want the admins-only reason", res)
	}
}

func TestANewDiskSetGetsAWeeklyImageAMonthlyCheckAndTheBalancedKeepRule(t *testing.T) {
	f := newDiskFixture(t)
	id := f.createSet()
	res := f.do(http.MethodGet, "/api/disks/sets", nil)
	sets := res["sets"].([]any)
	if len(sets) != 1 {
		t.Fatalf("sets = %v", res)
	}
	set := sets[0].(map[string]any)
	if set["id"] != id || set["schedule"] != defaultDiskSchedule || set["linuxMode"] != "files" || set["drillDays"] != float64(30) {
		t.Errorf("set = %v", set)
	}
	if keep := set["keep"].([]any); keep[2] != float64(4) || keep[3] != float64(6) {
		t.Errorf("keep = %v, want four weeks and six months", keep)
	}
}

func TestADiskSetIsRefusedWithoutADiskOrWithOneThatIsNotAttached(t *testing.T) {
	f := newDiskFixture(t)
	for _, disks := range [][]string{{}, {"GONE"}} {
		res := f.do(http.MethodPost, "/api/disks/sets", map[string]any{"name": "system", "disks": disks})
		if res["ok"] == true {
			t.Errorf("disks %v: created %v", disks, res)
		}
	}
}

func TestAnImageIsTakenListedCheckedAndRestored(t *testing.T) {
	f := newDiskFixture(t)
	id := f.createSet()
	if _, err := f.svc.BackupDiskSet(context.Background(), id); err != nil {
		t.Fatal(err)
	}

	res := f.do(http.MethodGet, "/api/disks/images?set="+id, nil)
	images, _ := res["images"].([]any)
	if len(images) != 1 {
		t.Fatalf("images = %v", res)
	}
	image := images[0].(map[string]any)["id"].(string)

	res = f.do(http.MethodPost, "/api/disks/sets/"+id+"/drill", map[string]any{"kind": "image"})
	if res["ok"] != true {
		t.Errorf("drill = %v", res)
	}
	set := f.do(http.MethodGet, "/api/disks/sets", nil)["sets"].([]any)[0].(map[string]any)
	if set["lastOk"] != true || set["imageCount"] != float64(1) {
		t.Errorf("set after an image = %v", set)
	}
	drill := set["drills"].(map[string]any)["image"].(map[string]any)
	if found, _ := drill["found"].(map[string]any); drill["ok"] != true || found == nil || found["sample"].(float64) < 1 {
		t.Errorf("image drill = %v, want what it read back", drill)
	}

	ask := map[string]any{"image": image, "source": "SRC1", "target": "DST1"}
	res = f.do(http.MethodPost, "/api/disks/restore/plan", ask)
	plan, _ := res["plan"].(map[string]any)
	if res["ok"] != true || plan["writeBytes"] != float64(1<<20) {
		t.Fatalf("plan = %v", res)
	}

	ask["typed"] = "Disk A"
	if res = f.do(http.MethodPost, "/api/disks/restore", ask); res["reason"] != "typed-name" {
		t.Errorf("restore with the source's name = %v, want typed-name", res)
	}
	ask["typed"] = "Disk B"
	res = f.do(http.MethodPost, "/api/disks/restore", ask)
	job, _ := res["job"].(map[string]any)
	if res["ok"] != true || job == nil {
		t.Fatalf("restore = %v", res)
	}
	deadline := time.Now().Add(10 * time.Second)
	for job["phase"] == "write" && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
		job = f.do(http.MethodGet, "/api/disks/restore/"+job["id"].(string), nil)["job"].(map[string]any)
	}
	if job["phase"] != "done" {
		t.Fatalf("restore job = %v", job)
	}
	want, _ := os.ReadFile(f.src)
	got, _ := os.ReadFile(f.dst)
	if !bytes.Equal(got[:len(want)], want) || len(got) != 2<<20 {
		t.Error("the target does not hold the image")
	}
}

func TestARestoreOntoASmallerDiskIsRefusedInThePlan(t *testing.T) {
	f := newDiskFixture(t)
	id := f.createSet()
	if _, err := f.svc.BackupDiskSet(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	images := f.do(http.MethodGet, "/api/disks/images?set="+id, nil)["images"].([]any)
	image := images[0].(map[string]any)["id"].(string)
	res := f.do(http.MethodPost, "/api/disks/restore/plan", map[string]any{"image": image, "source": "SRC1", "target": "SMALL1"})
	if res["reason"] != "target-too-small" {
		t.Errorf("plan = %v, want target-too-small", res)
	}
}

func TestADamagedImageFailsItsCheckWithAReasonToShow(t *testing.T) {
	f := newDiskFixture(t)
	id := f.createSet()
	if _, err := f.svc.BackupDiskSet(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	_, snap := f.repo.Latest()
	seg := snap.Files["SRC1/seg/000/00000000"]
	if seg.Data == nil {
		t.Fatalf("no first segment among %d files", len(snap.Files))
	}
	seg.Data = bytes.Clone(seg.Data)
	seg.Data[0] ^= 0xff
	snap.Files["SRC1/seg/000/00000000"] = seg

	res := f.do(http.MethodPost, "/api/disks/sets/"+id+"/drill", map[string]any{"kind": "image"})
	if res["ok"] == true || res["reason"] != errDiskImageDamaged.Error() || res["drill"].(map[string]any)["problem"] != diskimage.ProblemDamaged {
		t.Errorf("drill = %v", res)
	}
	set := f.do(http.MethodGet, "/api/disks/sets", nil)["sets"].([]any)[0].(map[string]any)
	if drill := set["drills"].(map[string]any)["image"].(map[string]any); drill["ok"] != false || drill["at"] == float64(0) || drill["problem"] != diskimage.ProblemDamaged || drill["subject"] != "SRC1" {
		t.Errorf("image drill = %v, want a failed check on record with what it found", drill)
	}
}

// ntfsDiskImage writes a disk with one MBR partition that holds the small
// NTFS volume go-ntfs tests itself with.
func ntfsDiskImage(t *testing.T) string {
	t.Helper()
	f, err := os.Open(filepath.Join("..", "diskimage", "testdata", "ntfs.img.gz"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close() //nolint:errcheck // opened for reading only
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	vol, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	img := make([]byte, 16<<20)
	e := img[446:]
	e[4] = 0x07
	binary.LittleEndian.PutUint32(e[8:], 2048)
	binary.LittleEndian.PutUint32(e[12:], uint32(len(vol)/512)) //nolint:gosec // G115: a 10 MiB volume
	img[510], img[511] = 0x55, 0xAA
	copy(img[2048*512:], vol)
	path := filepath.Join(t.TempDir(), "ntfs.img")
	if err := os.WriteFile(path, img, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestTheFilesOfAnImageAreListedAndCopiedOut(t *testing.T) {
	f := newDiskFixture(t)
	image := f.diskImageOf(t)

	const file = "/Partition 1/Folder A/Folder B/Hello world text document.txt"
	list := func(query string) map[string]string {
		res := f.do(http.MethodGet, "/api/disks/images/"+image+"/files"+query, nil)
		kinds := map[string]string{}
		for _, x := range res["files"].([]any) {
			e := x.(map[string]any)
			kinds[e["path"].(string)] = e["type"].(string)
		}
		return kinds
	}
	if got := list(""); len(got) != 1 || got["/Partition 1"] != "dir" {
		t.Fatalf("the image lists %v, want its one volume", got)
	}
	if got := list("?path=" + url.QueryEscape("/Partition 1/Folder A")); len(got) != 1 || got["/Partition 1/Folder A/Folder B"] != "dir" {
		t.Fatalf("Folder A lists %v", got)
	}
	if got := list("?path=" + url.QueryEscape("/Partition 1/Folder A/Folder B")); got[file] != "file" {
		t.Fatalf("Folder B lists %v", got)
	}

	res := f.do(http.MethodPost, "/api/disks/images/"+image+"/extract", map[string]any{"paths": []string{"/Partition 1/Folder A"}, "target": "restored"})
	if res["ok"] != true || res["count"].(float64) < 1 {
		t.Fatalf("extract = %v", res)
	}
	got, err := os.ReadFile(filepath.Join(filepath.FromSlash(f.root), "restored", "Partition 1", "Folder A", "Folder B", "Hello world text document.txt"))
	if err != nil || string(got) != "Hello world!" {
		t.Errorf("extracted file = %q, %v", got, err)
	}

	res = f.do(http.MethodPost, "/api/disks/images/"+image+"/extract", map[string]any{"paths": []string{file}, "target": "../outside"})
	if res["ok"] == true {
		t.Errorf("extract above the root = %v", res)
	}
}

// diskImageOf backs up the NTFS test image and answers its snapshot id.
func (f diskFixture) diskImageOf(t *testing.T) string {
	t.Helper()
	f.svc.SetDiskSource(writableImages{diskimage.ImageSource{Images: []diskimage.ImageFile{
		{Path: ntfsDiskImage(t), Identity: diskimage.Identity{Serial: "NTFS1", Model: "Disk N"}},
	}}})
	res := f.do(http.MethodPost, "/api/disks/sets", map[string]any{"name": "data", "disks": []string{"NTFS1"}})
	id := res["set"].(map[string]any)["id"].(string)
	if _, err := f.svc.BackupDiskSet(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	return f.do(http.MethodGet, "/api/disks/images?set="+id, nil)["images"].([]any)[0].(map[string]any)["id"].(string)
}

func TestCopyingFilesOutOfAnImageStopsAtALinkOutOfTheMount(t *testing.T) {
	f := newDiskFixture(t)
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(filepath.FromSlash(f.root), "linked")); err != nil {
		t.Skipf("this account cannot make links: %v", err)
	}
	image := f.diskImageOf(t)

	res := f.do(http.MethodPost, "/api/disks/images/"+image+"/extract", map[string]any{"paths": []string{"/Partition 1/Folder A"}, "target": "linked/restored"})
	if res["ok"] == true || res["code"] != "link-out-of-mount" {
		t.Fatalf("extract behind a link = %v, want the link refused with its code", res)
	}
	if entries, _ := os.ReadDir(outside); len(entries) > 0 {
		t.Errorf("%s got %s through the link", outside, entries[0].Name())
	}
}

func TestABigFolderOfAnImageIsListedInPages(t *testing.T) {
	f := newDiskFixture(t)
	image := f.diskImageOf(t)
	defer func(n int) { imageListCap = n }(imageListCap)
	imageListCap = 2

	var seen []string
	query := "?path=" + url.QueryEscape("/Partition 1")
	for range 3 {
		res := f.do(http.MethodGet, "/api/disks/images/"+image+"/files"+query, nil)
		files := res["files"].([]any)
		if len(files) > imageListCap {
			t.Fatalf("one page holds %d entries, more than the cap", len(files))
		}
		for _, x := range files {
			seen = append(seen, x.(map[string]any)["path"].(string))
		}
		next, _ := res["next"].(string)
		if next == "" {
			break
		}
		query = "?path=" + url.QueryEscape("/Partition 1") + "&after=" + url.QueryEscape(next)
	}
	want := []string{"/Partition 1/Folder A", "/Partition 1/ones.bin", "/Partition 1/System Volume Information"}
	if !slices.Equal(seen, want) {
		t.Fatalf("the pages list %v, want %v", seen, want)
	}
}

// windowsImages is an image source whose disks carry what the Windows source
// records: the release of the system and the drive letter of its volume.
type windowsImages struct{ writableImages }

func (s windowsImages) Open(ctx context.Context, ids []diskimage.Identity) ([]diskimage.Disk, error) {
	ds, err := s.writableImages.Open(ctx, ids)
	for i := range ds {
		ds[i] = windowsDisk{ds[i]}
	}
	return ds, err
}

type windowsDisk struct{ diskimage.Disk }

func (d windowsDisk) Layout() diskimage.Layout {
	l := d.Disk.Layout()
	l.System = map[string]string{"os": "windows", "windows.product": "Windows 11 Pro", "windows.release": "24H2"}
	l.Partitions = slices.Clone(l.Partitions)
	l.Partitions[0].Mount = "C:"
	return l
}

func TestAnImageNamesItsSystemAndTheMountAndUseOfEachPartition(t *testing.T) {
	f := newDiskFixture(t)
	f.svc.SetDiskSource(windowsImages{writableImages{diskimage.ImageSource{Images: []diskimage.ImageFile{
		{Path: ntfsDiskImage(t), Identity: diskimage.Identity{Serial: "NTFS1", Model: "Disk N"}, Used: []diskimage.Range{{Off: 1 << 20, Len: 64 << 10}}},
	}}}})
	res := f.do(http.MethodPost, "/api/disks/sets", map[string]any{"name": "laptop", "disks": []string{"NTFS1"}})
	id := res["set"].(map[string]any)["id"].(string)
	if _, err := f.svc.BackupDiskSet(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	image := f.do(http.MethodGet, "/api/disks/images?set="+id, nil)["images"].([]any)[0].(map[string]any)
	if image["system"] != "Windows 11 Pro 24H2" {
		t.Errorf("system = %v", image["system"])
	}
	part := image["disks"].([]any)[0].(map[string]any)["partitions"].([]any)[0].(map[string]any)
	if part["mount"] != "C:" || part["usedBytes"] != float64(64<<10) {
		t.Errorf("partition = %v, want C: with 64 KiB in use", part)
	}
}

func TestTheSystemOfAnImageIsNamedTheWayItsSourceRecordsIt(t *testing.T) {
	for _, c := range []struct {
		sys  map[string]string
		want string
	}{
		{map[string]string{"windows.product": "Windows 11 Pro", "windows.release": "24H2"}, "Windows 11 Pro 24H2"},
		{map[string]string{"windows.product": "Windows 10 Home"}, "Windows 10 Home"},
		{map[string]string{"linux.distro": "Fedora Linux 43 (Workstation Edition)"}, "Fedora Linux 43 (Workstation Edition)"},
		{map[string]string{"os": "linux"}, ""},
	} {
		if got := imageSystemName(c.sys); got != c.want {
			t.Errorf("imageSystemName(%v) = %q, want %q", c.sys, got, c.want)
		}
	}
}

func TestAQuickReturnPlansOnlyWhatChangedSinceTheImage(t *testing.T) {
	f := newDiskFixture(t)
	dir := t.TempDir()
	img := make([]byte, 24<<20)
	for i := range img {
		img[i] = byte(i / 4096)
	}
	src, other := filepath.Join(dir, "q.img"), filepath.Join(dir, "r.img")
	for _, p := range []string{src, other} {
		if err := os.WriteFile(p, img, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	f.svc.SetDiskSource(writableImages{diskimage.ImageSource{Images: []diskimage.ImageFile{
		{Path: src, Identity: diskimage.Identity{Serial: "Q1", Model: "Disk Q"}},
		{Path: other, Identity: diskimage.Identity{Serial: "R1", Model: "Disk R"}},
	}}})
	res := f.do(http.MethodPost, "/api/disks/sets", map[string]any{"name": "laptop", "disks": []string{"Q1"}})
	id := res["set"].(map[string]any)["id"].(string)
	if _, err := f.svc.BackupDiskSet(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	img[20<<20] ^= 0xFF
	if err := os.WriteFile(src, img, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.BackupDiskSet(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	images := f.do(http.MethodGet, "/api/disks/images?set="+id, nil)["images"].([]any)
	older := images[len(images)-1].(map[string]any)["id"].(string)

	plan := f.do(http.MethodPost, "/api/disks/restore/plan", map[string]any{"image": older, "source": "Q1", "target": "Q1"})["plan"].(map[string]any)
	quick, _ := plan["quickBytes"].(float64)
	if quick <= 0 || quick >= plan["writeBytes"].(float64) {
		t.Errorf("a quick return onto the same disk plans %v of %v bytes", plan["quickBytes"], plan["writeBytes"])
	}
	plan = f.do(http.MethodPost, "/api/disks/restore/plan", map[string]any{"image": older, "source": "Q1", "target": "R1"})["plan"].(map[string]any)
	if _, ok := plan["quickBytes"]; ok {
		t.Errorf("a restore onto another disk plans a quick return: %v", plan)
	}
}

func TestARestoreSaysWhichGrownPartitionKeptTheOldSizeOfItsFileSystem(t *testing.T) {
	f := newDiskFixture(t)
	dir := t.TempDir()
	img := make([]byte, 4<<20)
	diskimagetest.WriteGPT(img, []diskimagetest.Part{{First: 2048, Last: int64(len(img))/512 - 35, Type: diskimagetest.TypeBasicData, Name: "Daten"}})
	src, dst := filepath.Join(dir, "g1.img"), filepath.Join(dir, "g2.img")
	if err := os.WriteFile(src, img, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, make([]byte, 8<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	f.svc.SetDiskSource(writableImages{diskimage.ImageSource{Images: []diskimage.ImageFile{
		{Path: src, Identity: diskimage.Identity{Serial: "G1", Model: "Disk G"}},
		{Path: dst, Identity: diskimage.Identity{Serial: "G2", Model: "Disk H"}},
	}}})
	res := f.do(http.MethodPost, "/api/disks/sets", map[string]any{"name": "data", "disks": []string{"G1"}})
	id := res["set"].(map[string]any)["id"].(string)
	if _, err := f.svc.BackupDiskSet(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	image := f.do(http.MethodGet, "/api/disks/images?set="+id, nil)["images"].([]any)[0].(map[string]any)["id"].(string)

	res = f.do(http.MethodPost, "/api/disks/restore", map[string]any{"image": image, "source": "G1", "target": "G2", "grow": true, "typed": "Disk H"})
	job, _ := res["job"].(map[string]any)
	if job == nil {
		t.Fatalf("restore = %v", res)
	}
	deadline := time.Now().Add(10 * time.Second)
	for job["phase"] == "write" && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
		job = f.do(http.MethodGet, "/api/disks/restore/"+job["id"].(string), nil)["job"].(map[string]any)
	}
	unfilled, _ := job["unfilled"].([]any)
	if job["phase"] != "done" || len(unfilled) != 1 {
		t.Fatalf("job = %v, want one partition whose file system kept its size", job)
	}
	if u := unfilled[0].(map[string]any); u["name"] != "Daten" || u["why"] != diskimage.WhyNotHere {
		t.Errorf("unfilled = %v", u)
	}
}

// linuxDiskImage writes a GPT disk with the ESP and the ext4 root the file
// system lab made for the image check.
func linuxDiskImage(t *testing.T) string {
	t.Helper()
	vol := func(name string) []byte {
		f, err := os.Open(filepath.Join("..", "diskimage", "testdata", name+".img.gz")) //nolint:gosec // G304: a volume of testdata
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close() //nolint:errcheck // opened for reading only
		zr, err := gzip.NewReader(f)
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(zr)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	esp, root := vol("esp-linux"), vol("ext4-root")
	img := make([]byte, 16<<20)
	espFirst, rootFirst := int64(2048), int64(2048+len(esp)/512)
	diskimagetest.WriteGPT(img, []diskimagetest.Part{
		{First: espFirst, Last: rootFirst - 1, Type: diskimagetest.TypeESP, Name: "EFI"},
		{First: rootFirst, Last: rootFirst + int64(len(root))/512 - 1, Type: diskimagetest.TypeLinux, Name: "root"},
	})
	copy(img[espFirst*512:], esp)
	copy(img[rootFirst*512:], root)
	path := filepath.Join(t.TempDir(), "linux.img")
	if err := os.WriteFile(path, img, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestTheFilesOfALinuxImageAreListedAndCopiedOut(t *testing.T) {
	f := newDiskFixture(t)
	f.svc.SetDiskSource(writableImages{diskimage.ImageSource{Images: []diskimage.ImageFile{
		{Path: linuxDiskImage(t), Identity: diskimage.Identity{Serial: "LNX1", Model: "Disk L"}},
	}}})
	res := f.do(http.MethodPost, "/api/disks/sets", map[string]any{"name": "linux", "disks": []string{"LNX1"}})
	id := res["set"].(map[string]any)["id"].(string)
	if _, err := f.svc.BackupDiskSet(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	image := f.do(http.MethodGet, "/api/disks/images?set="+id, nil)["images"].([]any)[0].(map[string]any)["id"].(string)

	list := func(dir string) map[string]string {
		res := f.do(http.MethodGet, "/api/disks/images/"+image+"/files?path="+url.QueryEscape(dir), nil)
		kinds := map[string]string{}
		files, _ := res["files"].([]any)
		for _, x := range files {
			e := x.(map[string]any)
			kinds[e["path"].(string)] = e["type"].(string)
		}
		return kinds
	}
	if got := list(""); got["/EFI"] != "dir" || got["/root"] != "dir" {
		t.Fatalf("the image lists %v, want the ESP and the root", got)
	}
	if got := list("/root/etc"); got["/root/etc/fstab"] != "file" {
		t.Fatalf("etc lists %v", got)
	}
	if got := list("/EFI/EFI/debian"); got["/EFI/EFI/debian/grubx64.efi"] != "file" {
		t.Fatalf("the ESP lists %v", got)
	}
	res = f.do(http.MethodPost, "/api/disks/images/"+image+"/extract", map[string]any{"paths": []string{"/root/boot"}, "target": "restored"})
	if res["ok"] != true || res["count"] != float64(3) {
		t.Fatalf("extract = %v", res)
	}
	got, err := os.ReadFile(filepath.Join(filepath.FromSlash(f.root), "restored", "root", "boot", "vmlinuz-6.1.0-lab"))
	if err != nil || string(got) != "kernel" {
		t.Errorf("extracted kernel = %q, %v", got, err)
	}
}

// preparingImages is windowsImages with targets that record how they were
// readied for the start.
type preparingImages struct {
	windowsImages
	boot *[]diskimage.BootOptions
}

func (s preparingImages) OpenTarget(ctx context.Context, id diskimage.Identity) (diskimage.Target, error) {
	t, err := s.writableImages.OpenTarget(ctx, id)
	if err != nil {
		return nil, err
	}
	return preparingTarget{Target: t, boot: s.boot}, nil
}

type preparingTarget struct {
	diskimage.Target
	boot *[]diskimage.BootOptions
}

func (p preparingTarget) PrepareBoot(_ context.Context, o diskimage.BootOptions) (diskimage.BootResult, error) {
	*p.boot = append(*p.boot, o)
	return diskimage.BootResult{Prepared: true}, nil
}

func TestAWindowsRestoreFromTheAppReadiesTheCopyAndGivesItFreshIDsWhenAsked(t *testing.T) {
	f := newDiskFixture(t)
	dir := t.TempDir()
	img := make([]byte, 4<<20)
	diskimagetest.WriteGPT(img, []diskimagetest.Part{{First: 2048, Last: int64(len(img))/512 - 35, Type: diskimagetest.TypeBasicData, Name: "Windows"}})
	src, dst := filepath.Join(dir, "w1.img"), filepath.Join(dir, "w2.img")
	if err := os.WriteFile(src, img, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, make([]byte, 4<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	const disk = "04030201-0605-0807-090A-0B0C0D0E0F10"
	var boot []diskimage.BootOptions
	f.svc.SetDiskSource(preparingImages{windowsImages{writableImages{diskimage.ImageSource{Images: []diskimage.ImageFile{
		{Path: src, Identity: diskimage.Identity{Serial: "W1", Model: "Disk W", GUID: disk}},
		{Path: dst, Identity: diskimage.Identity{Serial: "W2", Model: "Disk X"}},
	}}}}, &boot})
	res := f.do(http.MethodPost, "/api/disks/sets", map[string]any{"name": "windows", "disks": []string{"W1"}})
	id := res["set"].(map[string]any)["id"].(string)
	if _, err := f.svc.BackupDiskSet(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	image := f.do(http.MethodGet, "/api/disks/images?set="+id, nil)["images"].([]any)[0].(map[string]any)["id"].(string)
	ask := map[string]any{"image": image, "source": "W1", "target": "W2", "noTpm": true, "newIds": true}
	plan, _ := f.do(http.MethodPost, "/api/disks/restore/plan", ask)["plan"].(map[string]any)
	if plan["sourceAttached"] != true {
		t.Fatalf("plan = %v, want the attached original noticed", plan)
	}

	ask["typed"] = "Disk X"
	job, _ := f.do(http.MethodPost, "/api/disks/restore", ask)["job"].(map[string]any)
	if job == nil {
		t.Fatal("no restore job")
	}
	deadline := time.Now().Add(10 * time.Second)
	for job["phase"] != "done" && job["phase"] != "failed" && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
		job = f.do(http.MethodGet, "/api/disks/restore/"+job["id"].(string), nil)["job"].(map[string]any)
	}
	if job["phase"] != "done" || job["boot"] != "prepared" {
		t.Fatalf("job = %v, want the start readied", job)
	}
	if len(boot) != 1 || !boot[0].NoTPM || !boot[0].Drivers || boot[0].IDs == nil || boot[0].IDs.OldDisk != disk {
		t.Fatalf("readied with %+v", boot)
	}
	f2, _ := os.Open(dst) //nolint:gosec // G304: the test's own image
	l, err := diskimage.ReadLayout(f2, diskimage.Identity{Size: 4 << 20, Sector: 512})
	_ = f2.Close()
	if err != nil || l.Identity.GUID != boot[0].IDs.NewDisk {
		t.Fatalf("the copy has disk ID %s, %v; the start was readied for %s", l.Identity.GUID, err, boot[0].IDs.NewDisk)
	}
}

func TestOnlyTheWindowsVolumeGetsTheBitLockerNote(t *testing.T) {
	for _, c := range []struct {
		p    diskPartitionView
		want bool
	}{
		{diskPartitionView{Role: "windows", BitLocker: true}, true},
		{diskPartitionView{Role: "data", BitLocker: true, Mount: "D:"}, false},
		{diskPartitionView{Role: "windows"}, false},
	} {
		if got := windowsBitLocker(c.p); got != c.want {
			t.Errorf("%+v: note %v, want %v", c.p, got, c.want)
		}
	}
}
