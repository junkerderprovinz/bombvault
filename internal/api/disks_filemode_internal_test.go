package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/diskimagetest"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/linuxdisk"
	"github.com/junkerderprovinz/bombvault/internal/restic"
)

func (e *placementEngine) Env(m restic.Mode) []string {
	return []string{"RESTIC_PASSWORD=" + m.Password}
}

// fileModeImages stands in for the Linux helper. Its disks go into an image
// in file mode: the file set first, as a snapshot the helper's restic writes
// into the repository, then the blocks with the records that name it. Its
// targets bring the files back after the blocks.
type fileModeImages struct {
	writableImages
	eng   *placementEngine
	store *diskimagetest.Repo
	// dir is the file set the helper backs up.
	dir string
	// fail is what backing the file set up fails with.
	fail error
	// noFiles leaves the record of the file set out, as images taken before
	// file sets were backed up did.
	noFiles bool
	spans   bool
	// encrypted puts the root inside a LUKS container whose passphrase is
	// "pw".
	encrypted bool

	mu       sync.Mutex
	mode     string
	repo     linuxdisk.FileRepo
	restored map[string][]byte
	from     linuxdisk.FileRepo
	keys     map[string][]byte
	// across names the target each disk of the image went onto, by the
	// image's name for it, once a restore of an image that spans disks
	// brought its files back.
	across map[string]diskimage.Identity
	// attached are the image files a start test put behind loop devices.
	attached []string
}

func (s *fileModeImages) AttachImages(_ context.Context, paths []string, ids []diskimage.Identity) ([]diskimage.Target, error) {
	var out []diskimage.Target
	for i, p := range paths {
		if _, err := os.Stat(p); err != nil {
			return nil, err
		}
		out = append(out, attachedImage{id: ids[i]})
	}
	s.mu.Lock()
	s.attached = paths
	s.mu.Unlock()
	return out, nil
}

// attachedImage is an image file of a start test behind a loop device.
type attachedImage struct{ id diskimage.Identity }

func (attachedImage) WriteAt(p []byte, _ int64) (int, error) { return len(p), nil }
func (a attachedImage) Identity() diskimage.Identity         { return a.id }
func (attachedImage) Sync() error                            { return nil }
func (attachedImage) Close() error                           { return nil }

func (s *fileModeImages) CheckKeys(_ context.Context, records, keys map[string][]byte) error {
	if records["luks/c7a1.img"] == nil {
		return errors.New("no header")
	}
	if string(keys["c7a1"]) != "pw" {
		return linuxdisk.PassphraseError("the passphrase given for the encrypted volume that holds / doesn't open it")
	}
	return nil
}

func fileModeStack() linuxdisk.Stack {
	return linuxdisk.Stack{
		System: map[string]string{"linux.bootloader": "grub"},
		Devices: []linuxdisk.Device{
			{Name: "sda", Kind: linuxdisk.KindDisk, Size: 1 << 20, PTType: "gpt"},
			{Name: "sda1", Kind: linuxdisk.KindPart, Parents: []string{"sda"}, PartN: 1, Size: 512 << 10, FSType: "ext4", UUID: "0f3c7d6e-3b8a-4e43-9a4c-2b1f6f0e7a11", Mounts: []linuxdisk.Mount{{Target: "/", Root: "/"}}},
		},
	}
}

func (s *fileModeImages) OpenFiles(ctx context.Context, ids []diskimage.Identity, mode string, r linuxdisk.FileRepo) ([]diskimage.Disk, error) {
	s.mu.Lock()
	s.mode, s.repo = mode, r
	s.mu.Unlock()
	files, err := listedRepo{Repo: s.store, eng: s.eng, at: filepath.ToSlash(r.Location)}.Backup(ctx, s.dir, "", r.Tags)
	if err != nil {
		return nil, err
	}
	if s.fail != nil {
		return nil, s.fail
	}
	disks, err := s.Open(ctx, ids)
	if err != nil {
		return nil, err
	}
	st := fileModeStack()
	records := map[string][]byte{"sfdisk/sda.dump": []byte("label: gpt\n")}
	if s.encrypted {
		st.Devices[1].FSType, st.Devices[1].Mounts = "crypto_LUKS", nil
		st.Devices = append(st.Devices, linuxdisk.Device{Name: "dm-0", Kind: linuxdisk.KindCrypt, Parents: []string{"sda1"}, FSType: "ext4", UUID: "9d0e", Mounts: []linuxdisk.Mount{{Target: "/", Root: "/"}}})
		st.Crypts = []linuxdisk.Crypt{{Device: "sda1", Mapper: "root", UUID: "c7a1", Type: "luks2"}}
		records["luks/c7a1.img"] = []byte("header")
	}
	if s.spans {
		st.Devices[0].Serial = "SRC1"
		st.Devices = append(st.Devices, linuxdisk.Device{Name: "sdb", Kind: linuxdisk.KindDisk, Size: 1 << 20, PTType: "gpt", Serial: "SRC2"})
		records["sfdisk/sdb.dump"] = []byte("label: gpt\n")
	}
	for name, v := range map[string]any{
		linuxdisk.RecordStack: st, linuxdisk.RecordPlan: linuxdisk.PlanSet(st),
		linuxdisk.RecordFiles: []linuxdisk.FileSnapshot{{ID: files.Summary.SnapshotID, Path: "/"}},
	} {
		b, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		records[name] = b
	}
	if s.noFiles {
		delete(records, linuxdisk.RecordFiles)
	}
	for i, d := range disks {
		disks[i] = recordedDisk{Disk: d, records: records}
	}
	return disks, nil
}

func (s *fileModeImages) OpenTarget(ctx context.Context, id diskimage.Identity) (diskimage.Target, error) {
	t, err := s.writableImages.OpenTarget(ctx, id)
	if err != nil {
		return nil, err
	}
	return filesTargetFake{Target: t, src: s}, nil
}

func (s *fileModeImages) OpenTargets(ctx context.Context, ids []diskimage.Identity) ([]diskimage.Target, error) {
	var out []diskimage.Target
	for _, id := range ids {
		t, err := s.OpenTarget(ctx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

func (s *fileModeImages) RestoreFiles(_ context.Context, targets map[string]diskimage.Target, records, keys map[string][]byte, r linuxdisk.FileRepo, progress func(string, float64)) ([]linuxdisk.Note, error) {
	s.mu.Lock()
	s.restored, s.from, s.keys, s.across = records, r, keys, map[string]diskimage.Identity{}
	for name, t := range targets {
		s.across[name] = t.Identity()
	}
	s.mu.Unlock()
	progress("files", 1)
	return nil, nil
}

// recordedDisk is a disk whose layout carries the records of a file mode
// image of a Linux disk set.
type recordedDisk struct {
	diskimage.Disk
	records map[string][]byte
}

func (d recordedDisk) Layout() diskimage.Layout {
	l := d.Disk.Layout()
	l.Files = d.records
	l.System = map[string]string{"linux.mode": linuxdisk.ModeFiles}
	l.Partitions = []diskimage.Partition{{Index: 1, Start: 512 << 10, Size: 512 << 10, FS: "ext4", Role: diskimage.RoleSystem, Mount: "/"}}
	return l
}

type filesTargetFake struct {
	diskimage.Target
	src *fileModeImages
}

func (t filesTargetFake) RestoreFiles(_ context.Context, records, keys map[string][]byte, r linuxdisk.FileRepo, progress func(string, float64)) ([]linuxdisk.Note, error) {
	t.src.mu.Lock()
	t.src.restored, t.src.from, t.src.keys = records, r, keys
	t.src.mu.Unlock()
	progress("files", 1)
	progress("boot", 1)
	return []linuxdisk.Note{{Code: linuxdisk.NoteFirmwareFallback, Text: "fallback"}}, nil
}

func newFileModeFixture(t *testing.T) (diskFixture, *fileModeImages) {
	t.Helper()
	f := newDiskFixture(t)
	src := &fileModeImages{writableImages: f.svc.disks.source.(writableImages), eng: f.eng, store: f.repo, dir: t.TempDir()}
	f.svc.SetDiskSource(src)
	return f, src
}

func (f diskFixture) waitForRestore(job map[string]any) map[string]any {
	f.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for job["phase"] != "done" && job["phase"] != "failed" && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
		job = f.do(http.MethodGet, "/api/disks/restore/"+job["id"].(string), nil)["job"].(map[string]any)
	}
	return job
}

func TestAFileModeImageKeepsItsFilesAndARestoreFromTheAppBringsThemBack(t *testing.T) {
	f, src := newFileModeFixture(t)
	id := f.createSet()
	if _, err := f.svc.BackupDiskSet(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if src.mode != linuxdisk.ModeFiles || src.repo.Location == "" || !slices.ContainsFunc(src.repo.Env, func(kv string) bool { return strings.HasPrefix(kv, "RESTIC_PASSWORD=") }) || src.repo.Host == "" {
		t.Fatalf("the helper was asked for %q into %+v", src.mode, src.repo)
	}
	run := ""
	for _, tag := range src.repo.Tags {
		if strings.HasPrefix(tag, "disk-run:") {
			run = tag
		}
	}
	if !slices.Contains(src.repo.Tags, diskimage.FilesTag(id)) || run == "" {
		t.Fatalf("file set tags %v", src.repo.Tags)
	}
	images, _ := f.do(http.MethodGet, "/api/disks/images?set="+id, nil)["images"].([]any)
	if len(images) != 1 {
		t.Fatalf("images = %v, want the image alone", images)
	}
	image := images[0].(map[string]any)["id"].(string)
	f.eng.mu.Lock()
	for _, sn := range f.eng.snaps[src.repo.Location] {
		if sn.ID == image && !slices.Contains(sn.Tags, run) {
			t.Errorf("the image %v does not carry the run's tag %s", sn.Tags, run)
		}
	}
	f.eng.mu.Unlock()

	ask := map[string]any{"image": image, "source": "SRC1", "target": "DST1", "grow": true, "quick": true}
	plan, _ := f.do(http.MethodPost, "/api/disks/restore/plan", ask)["plan"].(map[string]any)
	if plan == nil {
		t.Fatal("no plan")
	}
	ask["typed"] = "Disk B"
	res := f.do(http.MethodPost, "/api/disks/restore", ask)
	job, _ := res["job"].(map[string]any)
	if res["ok"] != true || job == nil {
		t.Fatalf("restore = %v", res)
	}
	job = f.waitForRestore(job)
	if job["phase"] != "done" {
		t.Fatalf("restore job = %v", job)
	}
	notes, _ := job["notes"].([]any)
	if len(notes) != 1 || notes[0].(map[string]any)["code"] != linuxdisk.NoteFirmwareFallback {
		t.Errorf("notes = %v", job["notes"])
	}
	if src.restored[linuxdisk.RecordFiles] == nil || src.restored[linuxdisk.RecordStack] == nil || src.from.Location != src.repo.Location {
		t.Errorf("the target restored files from %+v with records %v", src.from, src.restored)
	}
}

func TestAFileSetThatCannotBeBackedUpFailsTheImageAndLeavesNoSnapshot(t *testing.T) {
	f, src := newFileModeFixture(t)
	src.fail = errors.New("restic couldn't read 2 files of /var, /var/db for one, so the image would be missing them")
	id := f.createSet()
	if _, err := f.svc.BackupDiskSet(context.Background(), id); err == nil || !strings.Contains(err.Error(), "/var/db") {
		t.Fatalf("err = %v", err)
	}
	f.eng.mu.Lock()
	defer f.eng.mu.Unlock()
	for _, sn := range f.eng.snaps[src.repo.Location] {
		t.Errorf("snapshot %s %v stayed behind", sn.ID, sn.Tags)
	}
}

func TestABlockSetAsksTheHelperForBlockImages(t *testing.T) {
	f, src := newFileModeFixture(t)
	res := f.do(http.MethodPost, "/api/disks/sets", map[string]any{"name": "lvm", "disks": []string{"SRC1"}, "linuxMode": "block"})
	set, _ := res["set"].(map[string]any)
	if set == nil {
		t.Fatalf("create set = %v", res)
	}
	if _, err := f.svc.BackupDiskSet(context.Background(), set["id"].(string)); err != nil {
		t.Fatal(err)
	}
	if src.mode != linuxdisk.ModeBlock {
		t.Fatalf("mode %q", src.mode)
	}
}

func TestAFileModeImageWithoutItsFilesIsRefusedBeforeAnythingIsWritten(t *testing.T) {
	f, src := newFileModeFixture(t)
	src.noFiles = true
	id := f.createSet()
	if _, err := f.svc.BackupDiskSet(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	image := f.do(http.MethodGet, "/api/disks/images?set="+id, nil)["images"].([]any)[0].(map[string]any)["id"].(string)
	_, res := f.call(http.MethodPost, "/api/disks/restore/plan", map[string]any{"image": image, "source": "SRC1", "target": "DST1"})
	if res["ok"] == true || !strings.Contains(res["error"].(string), "files") {
		t.Fatalf("plan = %v", res)
	}
}

func TestAFileModeImageThatSpansDisksComesBackOntoADiskForEach(t *testing.T) {
	f, src := newFileModeFixture(t)
	src.spans = true
	dir := t.TempDir()
	for name, size := range map[string]int{"src2.img": 1 << 20, "dst2.img": 1 << 20} {
		if err := os.WriteFile(filepath.Join(dir, name), make([]byte, size), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	src.Images = append(src.Images,
		diskimage.ImageFile{Path: filepath.Join(dir, "src2.img"), Identity: diskimage.Identity{Serial: "SRC2", Model: "Disk D"}},
		diskimage.ImageFile{Path: filepath.Join(dir, "dst2.img"), Identity: diskimage.Identity{Serial: "DST2", Model: "Disk E"}})
	res := f.do(http.MethodPost, "/api/disks/sets", map[string]any{"name": "system", "disks": []string{"SRC1", "SRC2"}})
	set, _ := res["set"].(map[string]any)
	if set == nil {
		t.Fatalf("create set = %v", res)
	}
	id := set["id"].(string)
	if _, err := f.svc.BackupDiskSet(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	listed := f.do(http.MethodGet, "/api/disks/images?set="+id, nil)["images"].([]any)[0].(map[string]any)
	if listed["together"] != true {
		t.Errorf("the image's disks are not marked to come back together: %v", listed)
	}
	image := listed["id"].(string)

	ask := map[string]any{"image": image, "source": "SRC1", "target": "DST1"}
	if _, res := f.call(http.MethodPost, "/api/disks/restore/plan", ask); res["ok"] == true || !strings.Contains(fmt.Sprint(res["error"]), "spans 2 disks") {
		t.Fatalf("a plan without a disk for SRC2 = %v", res)
	}
	ask["others"] = []map[string]any{{"source": "SRC2", "target": "DST1"}}
	if _, res := f.call(http.MethodPost, "/api/disks/restore/plan", ask); res["ok"] == true {
		t.Fatalf("both disks planned onto DST1: %v", res)
	}
	ask["others"] = []map[string]any{{"source": "SRC2", "target": "DST2"}}
	plan, _ := f.do(http.MethodPost, "/api/disks/restore/plan", ask)["plan"].(map[string]any)
	others, _ := plan["others"].([]any)
	if len(others) != 1 || others[0].(map[string]any)["target"].(map[string]any)["id"] != "DST2" {
		t.Fatalf("the other disk is planned as %v", plan["others"])
	}

	ask["typed"] = "Disk B"
	start := f.do(http.MethodPost, "/api/disks/restore", ask)
	job, _ := start["job"].(map[string]any)
	if start["ok"] != true || job == nil {
		t.Fatalf("restore = %v", start)
	}
	if job = f.waitForRestore(job); job["phase"] != "done" {
		t.Fatalf("restore job = %v", job)
	}
	if src.across["sda"].Serial != "DST1" || src.across["sdb"].Serial != "DST2" {
		t.Errorf("the files came back across %v", src.across)
	}
}

func TestAFileModeImageNeedsTheLinuxHelperToComeBack(t *testing.T) {
	f, src := newFileModeFixture(t)
	id := f.createSet()
	if _, err := f.svc.BackupDiskSet(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	image := f.do(http.MethodGet, "/api/disks/images?set="+id, nil)["images"].([]any)[0].(map[string]any)["id"].(string)
	f.svc.SetDiskSource(src.writableImages)
	_, res := f.call(http.MethodPost, "/api/disks/restore/plan", map[string]any{"image": image, "source": "SRC1", "target": "DST1"})
	if res["ok"] == true || res["reason"] != "needs-rescue" {
		t.Fatalf("plan on a computer without the helper = %v", res)
	}
}

func TestAPartitionKeptAsFilesIsNotRestoredFromTheBlocks(t *testing.T) {
	f, _ := newFileModeFixture(t)
	id := f.createSet()
	if _, err := f.svc.BackupDiskSet(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	image := f.do(http.MethodGet, "/api/disks/images?set="+id, nil)["images"].([]any)[0].(map[string]any)["id"].(string)
	_, res := f.call(http.MethodPost, "/api/disks/restore/partition/plan", map[string]any{"image": image, "source": "SRC1", "target": "DST1", "partition": "p1", "onto": "p1"})
	if res["ok"] == true || res["reason"] != "partition-files" {
		t.Fatalf("partition plan = %v", res)
	}
}

func TestTheFileSetsOfAnImageTheKeepRuleLetGoAreForgottenWithIt(t *testing.T) {
	ctx := context.Background()
	repo := diskimagetest.NewRepo()
	dir := t.TempDir()
	snap := func(tags ...string) string {
		b, err := repo.Backup(ctx, dir, "", tags)
		if err != nil {
			t.Fatal(err)
		}
		return b.Summary.SnapshotID
	}
	snap(diskimage.SetTag("s1"), diskimage.RunTag("kept"))
	keptFiles := snap(diskimage.FilesTag("s1"), diskimage.RunTag("kept"))
	snap(diskimage.FilesTag("s1"), diskimage.RunTag("gone"))
	otherSet := snap(diskimage.FilesTag("s2"), diskimage.RunTag("gone"))

	(&Service{}).forgetLooseFiles(ctx, "s1", repo)

	left := func(tag string) []string {
		snaps, err := repo.Snapshots(ctx, tag)
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, s := range snaps {
			ids = append(ids, s.ID)
		}
		return ids
	}
	if got := left(diskimage.FilesTag("s1")); !slices.Equal(got, []string{keptFiles}) {
		t.Errorf("file sets of s1 left: %v, want only %s", got, keptFiles)
	}
	if got := left(diskimage.FilesTag("s2")); !slices.Equal(got, []string{otherSet}) {
		t.Errorf("the file sets of another set went too: %v", got)
	}
}

func TestAnEncryptedFileModeImageAsksForItsPassphraseAndTriesItBeforeWriting(t *testing.T) {
	f, src := newFileModeFixture(t)
	src.encrypted = true
	id := f.createSet()
	if _, err := f.svc.BackupDiskSet(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	image := f.do(http.MethodGet, "/api/disks/images?set="+id, nil)["images"].([]any)[0].(map[string]any)["id"].(string)
	ask := map[string]any{"image": image, "source": "SRC1", "target": "DST1"}
	plan, _ := f.do(http.MethodPost, "/api/disks/restore/plan", ask)["plan"].(map[string]any)
	secrets, _ := plan["secrets"].([]any)
	if len(secrets) != 1 || secrets[0].(map[string]any)["id"] != "c7a1" || secrets[0].(map[string]any)["name"] != "/" {
		t.Fatalf("the plan asks for %v", plan["secrets"])
	}
	ask["typed"] = "Disk B"
	for keys, want := range map[string]any{"none": nil, "wrong": map[string]string{"c7a1": "nope"}} {
		ask["keys"] = want
		_, res := f.call(http.MethodPost, "/api/disks/restore", ask)
		if res["ok"] == true || res["reason"] != "passphrase" {
			t.Fatalf("a restore with %s passphrase = %v", keys, res)
		}
	}
	if src.restored != nil {
		t.Fatal("the restore went ahead without the passphrase")
	}
	ask["keys"] = map[string]string{"c7a1": "pw"}
	res := f.do(http.MethodPost, "/api/disks/restore", ask)
	job := f.waitForRestore(res["job"].(map[string]any))
	if job["phase"] != "done" {
		t.Fatalf("restore job = %v", job)
	}
	if string(src.keys["c7a1"]) != "pw" {
		t.Errorf("the helper got the passphrases %v", src.keys)
	}
}

// writeFiles puts files into dir, the file set the helper backs up.
func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

var linuxRootFiles = map[string]string{
	"etc/fstab":                 "UUID=0f3c7d6e-3b8a-4e43-9a4c-2b1f6f0e7a11 / ext4 defaults 0 1\n",
	"boot/vmlinuz-6.1.0-lab":    "kernel",
	"boot/initrd.img-6.1.0-lab": "initrd",
	"home/jo/notes.txt":         "hello",
	"home/jo/projects/plan.txt": "plan",
}

// fileModeImage takes a file mode image of the fixture's set and returns
// the set and the image.
func fileModeImage(t *testing.T, f diskFixture, src *fileModeImages) (string, string) {
	t.Helper()
	writeFiles(t, src.dir, linuxRootFiles)
	id := f.createSet()
	if _, err := f.svc.BackupDiskSet(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	return id, f.do(http.MethodGet, "/api/disks/images?set="+id, nil)["images"].([]any)[0].(map[string]any)["id"].(string)
}

func TestTheFilesOfAFileModeImageAreBrowsedAndCopiedOut(t *testing.T) {
	f, src := newFileModeFixture(t)
	_, image := fileModeImage(t, f, src)
	list := func(dir string) map[string]any {
		res := f.do(http.MethodGet, "/api/disks/images/"+image+"/files?path="+url.QueryEscape(dir), nil)
		got := map[string]any{}
		files, _ := res["files"].([]any)
		for _, x := range files {
			e := x.(map[string]any)
			got[e["path"].(string)] = e["type"]
			if e["type"] == "file" {
				got[e["path"].(string)] = e["size"]
			}
		}
		return got
	}
	if got := list(""); got["/root"] != "dir" || len(got) != 1 {
		t.Fatalf("the image lists %v, want the root file system", got)
	}
	if got := list("/root"); got["/root/etc"] != "dir" || got["/root/home"] != "dir" || got["/root/boot"] != "dir" {
		t.Fatalf("the root lists %v", got)
	}
	if got := list("/root/home/jo"); got["/root/home/jo/notes.txt"] != float64(5) || got["/root/home/jo/projects"] != "dir" {
		t.Fatalf("a home folder lists %v", got)
	}
	res := f.do(http.MethodPost, "/api/disks/images/"+image+"/extract", map[string]any{"paths": []string{"/root/home/jo"}, "target": "restored"})
	if res["ok"] != true || res["count"] != float64(2) {
		t.Fatalf("extract = %v", res)
	}
	got, err := os.ReadFile(filepath.Join(filepath.FromSlash(f.root), "restored", "root", "home", "jo", "projects", "plan.txt"))
	if err != nil || string(got) != "plan" {
		t.Errorf("extracted file = %q, %v", got, err)
	}
}

// folderRepo is a repository that writes a folder of a snapshot out in one
// go, as restic does.
type folderRepo struct {
	diskimage.Repo
	calls *[]string
}

func (r folderRepo) RestoreFolder(ctx context.Context, snapshotID, root, rel, target string) error {
	*r.calls = append(*r.calls, root+" "+rel+" "+filepath.Base(target))
	return r.Dump(ctx, snapshotID, path.Join(root, rel, "notes.txt"), io.Discard)
}

func TestAFolderOfAFileModeImageIsCopiedOutInOneGoWhereTheRepositoryCan(t *testing.T) {
	f, src := newFileModeFixture(t)
	_, image := fileModeImage(t, f, src)
	var calls []string
	open := f.svc.disks.openRepo
	f.svc.disks.openRepo = func(eng ResticEngine, at string, m restic.Mode) diskimage.Repo {
		return folderRepo{Repo: open(eng, at, m), calls: &calls}
	}
	res := f.do(http.MethodPost, "/api/disks/images/"+image+"/extract", map[string]any{"paths": []string{"/root/home/jo", "/root/etc/fstab"}, "target": "restored"})
	if res["ok"] != true || res["count"] != float64(3) {
		t.Fatalf("extract = %v", res)
	}
	if !slices.Equal(calls, []string{"/ home/jo root"}) {
		t.Errorf("the repository was asked for %v, want the folder in one go", calls)
	}
	if got, err := os.ReadFile(filepath.Join(filepath.FromSlash(f.root), "restored", "root", "etc", "fstab")); err != nil || string(got) != linuxRootFiles["etc/fstab"] {
		t.Errorf("the picked file = %q, %v", got, err)
	}
}

func TestTheCheckOfAFileModeImageReadsItsFileSets(t *testing.T) {
	f, src := newFileModeFixture(t)
	id, _ := fileModeImage(t, f, src)
	d, err := f.svc.RunDiskDrill(context.Background(), id, diskDrillImage)
	if err != nil {
		t.Fatal(err)
	}
	v := newDiskDrillView(d)
	if !d.OK || v.Found == nil || v.Found.FileSets != 1 || v.Found.Files == 0 || v.Found.Mounts != 1 || v.Found.Kernel != "6.1.0-lab" {
		t.Fatalf("the check found %+v in %q", v.Found, d.Detail)
	}

	snaps, err := f.repo.Snapshots(context.Background(), diskimage.FilesTag(id))
	if err != nil || len(snaps) != 1 {
		t.Fatal(snaps, err)
	}
	if err := f.repo.Forget(context.Background(), []string{snaps[0].ID}); err != nil {
		t.Fatal(err)
	}
	d, err = f.svc.RunDiskDrill(context.Background(), id, diskDrillImage)
	if err != nil {
		t.Fatal(err)
	}
	if v := newDiskDrillView(d); d.OK || v.Problem != diskimage.ProblemFileSet || v.Subject != "/" {
		t.Errorf("a check without the file set = %+v, %q", v, d.Detail)
	}
}

func TestTheStartTestBringsTheFilesOfAFileModeImageBackThroughTheHelper(t *testing.T) {
	f, src := newFileModeFixture(t)
	f.canBootHere(false)
	id := f.createSet()
	if _, err := f.svc.BackupDiskSet(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	res := f.do(http.MethodPost, "/api/disks/sets/"+id+"/drill", map[string]any{"kind": "boot"})
	if res["ok"] != true {
		t.Fatalf("start = %v", res)
	}
	if drill := f.bootState(id)["drill"].(map[string]any); drill["ok"] != true || drill["outcome"] != "started" {
		t.Errorf("drill = %v", drill)
	}
	src.mu.Lock()
	defer src.mu.Unlock()
	if len(src.attached) != 1 || src.restored == nil || src.from.Location == "" || len(src.across) != 1 {
		t.Errorf("attached %v, restored %d records from %+v onto %v", src.attached, len(src.restored), src.from, src.across)
	}
	if _, ok := src.across["sda"]; !ok {
		t.Errorf("the files went onto %v, want the image's sda", src.across)
	}
}

// filesWithoutLoops is the helper of a computer that can't put image files
// behind loop devices.
type filesWithoutLoops struct {
	diskimage.Source
	fileModeSource
}

func TestTheStartTestRefusesAFileModeImageWhereNoHelperCanTakeItsFiles(t *testing.T) {
	f, src := newFileModeFixture(t)
	f.canBootHere(false)
	id := f.createSet()
	if _, err := f.svc.BackupDiskSet(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	f.svc.SetDiskSource(filesWithoutLoops{src, src})
	_, res := f.call(http.MethodPost, "/api/disks/sets/"+id+"/drill", map[string]any{"kind": "boot"})
	if res["ok"] == true || res["reason"] != "files" {
		t.Fatalf("start = %v", res)
	}
}

type remoteDiskEngine struct{ ResticEngine }

func (remoteDiskEngine) Env(restic.Mode) []string { return nil }

func (remoteDiskEngine) BackupDirFrom(context.Context, string, string, string, []string, restic.Mode) (restic.Summary, error) {
	return restic.Summary{}, nil
}

func (remoteDiskEngine) LsTreeTimes(context.Context, string, string, string, restic.Mode) ([]restic.NodeTime, error) {
	return nil, nil
}

func TestADiskImageReachesTheEngineOfARemoteRepository(t *testing.T) {
	s := &Service{}
	eng := unlockOnLockErr{ResticEngine: guardOwnData(remoteDiskEngine{}, s), s: s}
	if _, err := fileRepo(eng, "rclone:webdav:backups", restic.Mode{}); err != nil {
		t.Errorf("file set: %v", err)
	}
	if _, ok := engineAs[diskEngine](eng); !ok {
		t.Error("blocks: the engine below the unlock retry is not found")
	}
}
