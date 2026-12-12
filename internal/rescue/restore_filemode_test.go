package rescue_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/linuxdisk"
	"github.com/junkerderprovinz/bombvault/internal/rescue"
)

// linuxImage is an image of a Linux system disk taken while it ran in
// another machine: the blocks of its ESP, and its ext4 root as the files
// of a snapshot.
func linuxImage(t *testing.T, files []linuxdisk.FileSnapshot) (rescue.Image, map[string][]byte) {
	t.Helper()
	const mb = int64(1) << 20
	stack := linuxdisk.Stack{
		System: map[string]string{"linux.bootloader": "grub", "linux.grub-efi": "x86_64-efi", "linux.initramfs": "initramfs-tools", "machine": "4c4c4544-0042-3510-8051-b4c04f4e3332"},
		Devices: []linuxdisk.Device{
			{Name: "sda", Kind: linuxdisk.KindDisk, Size: 64 << 30, PTType: "gpt"},
			{Name: "sda1", Kind: linuxdisk.KindPart, Parents: []string{"sda"}, PartN: 1, Start: mb, Size: 260 * mb, PartType: "c12a7328-f81f-11d2-ba4b-00a0c93ec93b", FSType: "vfat", UUID: "AB12-CD34", Mounts: []linuxdisk.Mount{{Target: "/boot/efi", Root: "/"}}},
			{Name: "sda2", Kind: linuxdisk.KindPart, Parents: []string{"sda"}, PartN: 2, Start: 261 * mb, Size: 64<<30 - 262*mb, FSType: "ext4", UUID: "0f3c7d6e-3b8a-4e43-9a4c-2b1f6f0e7a11", Mounts: []linuxdisk.Mount{{Target: "/", Root: "/"}}},
		},
	}
	recs := map[string][]byte{
		"sfdisk/sda.dump": []byte("label: gpt\ndevice: /dev/sda\n\n/dev/sda1 : start=2048, size=532480, type=C12A7328-F81F-11D2-BA4B-00A0C93EC93B\n/dev/sda2 : start=534528, size=133681152, type=0FC63DAF-8483-4772-8E79-3D69C47D8E44\n"),
	}
	for name, v := range map[string]any{linuxdisk.RecordStack: stack, linuxdisk.RecordPlan: linuxdisk.PlanSet(stack), linuxdisk.RecordFiles: files} {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		recs[name] = b
	}
	if files == nil {
		delete(recs, linuxdisk.RecordFiles)
	}
	layout := diskimage.Layout{
		Identity: diskimage.Identity{Serial: "QM00001", Model: "QEMU HARDDISK", Bus: "sata", Size: 64 << 30, Sector: 512},
		Scheme:   "gpt",
		Partitions: []diskimage.Partition{
			{Index: 1, Start: mb, Size: 260 * mb, Role: diskimage.RoleESP, FS: "vfat", Mount: "/boot/efi"},
			{Index: 2, Start: 261 * mb, Size: 64<<30 - 262*mb, Role: diskimage.RoleSystem, FS: "ext4", Mount: "/"},
		},
		System: map[string]string{"linux.mode": linuxdisk.ModeFiles, "linux.name": "Debian GNU/Linux 13 (trixie)"},
	}
	img := rescue.Image{ID: "img-linux", Host: "bv-1a2b3c4d5e6f", SetID: "set2", SetName: "Debian", At: time.Unix(1_765_000_000, 0), Disks: []diskimage.Layout{layout}, Stored: []int64{300 << 20}}
	return img, recs
}

func linuxService(t *testing.T, r *fakeRunner, files []linuxdisk.FileSnapshot) (*rescue.Service, *fakeCatalog, *memTarget) {
	t.Helper()
	img, recs := linuxImage(t, files)
	cat := &fakeCatalog{images: map[string][]rescue.Image{"rest:https://tower:8000/files": {img}}, records: recs, written: []byte("GPT and the ESP")}
	root := computer(t)
	root.file(t, "sys/class/dmi/id/product_uuid", "9b2e61f0-77c4-4d1a-a0de-5e0c3f1b8a27\n")
	root.file(t, "sys/firmware/efi/fw_platform_size", "64\n")
	s := newService(t, root, r, cat, nil, fakeProbe{"rest:https://tower:8000/files": "pw"})
	tgt := &memTarget{}
	s.OpenTarget = func(dev diskimage.BlockDevice, want diskimage.Identity, typed string, need int64) (diskimage.Target, error) {
		if err := diskimage.CheckTarget(dev, want, typed, diskimage.Usage{}, need); err != nil {
			return nil, err
		}
		tgt.id = dev.Identity
		return tgt, nil
	}
	if _, err := s.Find(context.Background(), "rest", map[string]string{"url": "https://tower:8000/files", "password": "pw"}); err != nil {
		t.Fatal(err)
	}
	return s, cat, tgt
}

func TestTheStickRestoresARunningSystemsImageWithItsFilesAndSaysWhatToKnow(t *testing.T) {
	r := &fakeRunner{}
	s, cat, tgt := linuxService(t, r, []linuxdisk.FileSnapshot{{ID: "5f2c9d1e", Path: "/", Bytes: 280 << 20}})
	ctx := context.Background()
	ask := rescue.RestoreAsk{Image: "img-linux", Target: "nvme-S7KH", Grow: true, Quick: true}
	p, err := s.Plan(ctx, ask)
	if err != nil {
		t.Fatal(err)
	}
	if p.QuickBytes != 0 || slices.ContainsFunc(p.Steps, func(st rescue.PlanStep) bool { return st.Action != "write" }) {
		t.Errorf("a file mode image is planned to grow or go on quickly: %+v", p)
	}

	h := s.Handler(http.NotFoundHandler(), nil, "", nil)
	ask.Typed = "samsung ssd 990 evo plus 2tb"
	var res struct {
		OK     bool
		Reason string
		Job    rescue.JobView
	}
	post(t, h, "/api/disks/restore", ask, &res)
	if !res.OK {
		t.Fatalf("start: %+v", res)
	}
	var job struct {
		OK  bool
		Job rescue.JobView
	}
	deadline := time.Now().Add(5 * time.Second)
	for job.Job.Phase != "done" && job.Job.Phase != "failed" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
		get(t, h, "/api/disks/restore/"+res.Job.ID, &job)
	}
	if job.Job.Phase != "done" {
		t.Fatalf("the restore ended as %+v", job.Job)
	}
	if string(tgt.data) != "GPT and the ESP" || !tgt.closed {
		t.Errorf("the disk holds %q, closed %v", tgt.data, tgt.closed)
	}
	if len(cat.restored) != 1 || !strings.HasPrefix(cat.restored[0], "5f2c9d1e:/ -> ") {
		t.Errorf("restored files %v", cat.restored)
	}
	notes := func(code string) bool {
		return slices.ContainsFunc(job.Job.Notes, func(n linuxdisk.Note) bool { return n.Code == code })
	}
	if !notes(linuxdisk.NoteOtherHardware) || notes(linuxdisk.NoteFirmwareFallback) {
		t.Errorf("the job tells %+v", job.Job.Notes)
	}
	for _, want := range []string{
		"sfdisk --no-reread --no-tell-kernel --wipe never --wipe-partitions never /dev/nvme0n1",
		"mkfs.ext4 -F -q -U 0f3c7d6e-3b8a-4e43-9a4c-2b1f6f0e7a11",
		"mount -t efivarfs efivarfs",
		"grub-install --target=x86_64-efi",
	} {
		if !r.ranLike(want) && !r.ranWith(want) {
			t.Errorf("did not run %q:\n%s", want, strings.Join(r.ran, "\n"))
		}
	}
	if r.ranLike("efibootmgr --create") {
		t.Errorf("the Windows boot repair ran on a Linux disk:\n%s", strings.Join(r.ran, "\n"))
	}
}

func TestTheStickRefusesAFileModeImageWithoutItsFilesBeforeWriting(t *testing.T) {
	s, _, tgt := linuxService(t, &fakeRunner{}, nil)
	_, err := s.Start(context.Background(), rescue.RestoreAsk{Image: "img-linux", Target: "nvme-S7KH", Typed: "samsung ssd 990 evo plus 2tb"})
	if err == nil || !strings.Contains(err.Error(), "files") {
		t.Fatalf("err = %v", err)
	}
	if tgt.id.Serial != "" {
		t.Error("the disk was opened for an image that can't come back")
	}
}

// encrypt puts the root of the image in cat inside a LUKS container whose
// header the image kept.
func encrypt(t *testing.T, cat *fakeCatalog) {
	t.Helper()
	var st linuxdisk.Stack
	if err := json.Unmarshal(cat.records[linuxdisk.RecordStack], &st); err != nil {
		t.Fatal(err)
	}
	st.Devices[2].FSType, st.Devices[2].Mounts = "crypto_LUKS", nil
	st.Devices = append(st.Devices, linuxdisk.Device{Name: "dm-0", Kind: linuxdisk.KindCrypt, Parents: []string{"sda2"}, FSType: "ext4", UUID: "9d0e", Mounts: []linuxdisk.Mount{{Target: "/", Root: "/"}}})
	st.Crypts = []linuxdisk.Crypt{{Device: "sda2", Mapper: "root", UUID: "c7a1", Type: "luks2"}}
	for name, v := range map[string]any{linuxdisk.RecordStack: st, linuxdisk.RecordPlan: linuxdisk.PlanSet(st)} {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		cat.records[name] = b
	}
	cat.records["luks/c7a1.img"] = []byte("header")
}

func TestTheStickAsksForThePassphraseOfAnEncryptedImageAndTriesItBeforeWriting(t *testing.T) {
	r := &fakeRunner{}
	s, cat, tgt := linuxService(t, r, []linuxdisk.FileSnapshot{{ID: "5f2c9d1e", Path: "/", Bytes: 280 << 20}})
	encrypt(t, cat)
	ctx := context.Background()
	ask := rescue.RestoreAsk{Image: "img-linux", Target: "nvme-S7KH", Typed: "samsung ssd 990 evo plus 2tb"}
	p, err := s.Plan(ctx, ask)
	if err != nil {
		t.Fatal(err)
	}
	if want := []linuxdisk.Secret{{Kind: linuxdisk.SecretLUKS, ID: "c7a1", Name: "/"}}; !slices.Equal(p.Secrets, want) {
		t.Fatalf("the plan asks for %+v", p.Secrets)
	}
	if _, err := s.Start(ctx, ask); err == nil || !strings.Contains(err.Error(), "passphrase") {
		t.Fatalf("a start without the passphrase: %v", err)
	}
	r.failOnce = map[string]error{"cryptsetup open --test-passphrase": errors.New("exit status 2")}
	ask.Keys = map[string]string{"c7a1": "nope"}
	if _, err := s.Start(ctx, ask); !errors.As(err, new(linuxdisk.PassphraseError)) || !strings.Contains(err.Error(), "doesn't open") {
		t.Fatalf("a start with a wrong passphrase: %v", err)
	}
	if tgt.id.Serial != "" {
		t.Fatal("the disk was opened before the passphrase was right")
	}
	ask.Keys = map[string]string{"c7a1": "pw"}
	job, err := s.Start(ctx, ask)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for job.Phase != "done" && job.Phase != "failed" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
		job, _ = s.Job(job.ID)
	}
	if job.Phase != "done" {
		t.Fatalf("the restore ended as %+v", job)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	opened := false
	for line, in := range r.inputs {
		opened = opened || strings.HasPrefix(line, "cryptsetup open --key-file - /dev/nvme0n1p2") && in == "pw"
	}
	if !opened {
		t.Errorf("the container was not opened with its passphrase:\n%s", strings.Join(r.ran, "\n"))
	}
}

// onZFS puts the root of the image in cat on a ZFS pool.
func onZFS(t *testing.T, cat *fakeCatalog) {
	t.Helper()
	var st linuxdisk.Stack
	if err := json.Unmarshal(cat.records[linuxdisk.RecordStack], &st); err != nil {
		t.Fatal(err)
	}
	st.Devices[2].FSType, st.Devices[2].Mounts = "zfs_member", nil
	st.Pools = []linuxdisk.Pool{{Name: "rpool", Vdevs: []linuxdisk.Vdev{{Devices: []string{"sda2"}}}, Datasets: []linuxdisk.Dataset{
		{Name: "rpool", Type: "filesystem", Mountpoint: "/", Target: "/"},
	}}}
	for name, v := range map[string]any{linuxdisk.RecordStack: st, linuxdisk.RecordPlan: linuxdisk.PlanSet(st)} {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		cat.records[name] = b
	}
}

func TestTheStickRefusesAZFSImageBeforeWritingWhenTheModuleDoesNotLoad(t *testing.T) {
	r := &fakeRunner{fail: map[string]error{"modprobe zfs": errors.New("modprobe: ERROR: could not insert 'zfs': Key was rejected by service")}}
	s, cat, tgt := linuxService(t, r, []linuxdisk.FileSnapshot{{ID: "5f2c9d1e", Path: "/", Bytes: 280 << 20}})
	onZFS(t, cat)
	ask := rescue.RestoreAsk{Image: "img-linux", Target: "nvme-S7KH", Typed: "samsung ssd 990 evo plus 2tb"}
	h := s.Handler(http.NotFoundHandler(), nil, "", nil)
	var res struct {
		OK     bool
		Reason string
		Error  string
	}
	post(t, h, "/api/disks/restore", ask, &res)
	if res.OK || res.Reason != "zfs" || !strings.Contains(res.Error, "Key was rejected") {
		t.Fatalf("start: %+v", res)
	}
	if tgt.id.Serial != "" {
		t.Fatal("the disk was opened for a pool the stick can't make")
	}

	delete(r.fail, "modprobe zfs")
	if _, err := s.Plan(context.Background(), ask); err != nil {
		t.Fatalf("with the module loaded: %v", err)
	}
}

// spanningImage is an image of a system whose root lies in a volume group
// over two disks, sda and sdb.
func spanningImage(t *testing.T) (rescue.Image, map[string][]byte) {
	t.Helper()
	const mb = int64(1) << 20
	stack := linuxdisk.Stack{
		System: map[string]string{"linux.bootloader": "grub", "linux.grub-efi": "x86_64-efi", "linux.initramfs": "initramfs-tools"},
		Devices: []linuxdisk.Device{
			{Name: "sda", Kind: linuxdisk.KindDisk, Size: 64 << 30, PTType: "gpt", Serial: "QM00001"},
			{Name: "sda1", Kind: linuxdisk.KindPart, Parents: []string{"sda"}, PartN: 1, Start: mb, Size: 260 * mb, PartType: "c12a7328-f81f-11d2-ba4b-00a0c93ec93b", FSType: "vfat", UUID: "AB12-CD34", Mounts: []linuxdisk.Mount{{Target: "/boot/efi", Root: "/"}}},
			{Name: "sda2", Kind: linuxdisk.KindPart, Parents: []string{"sda"}, PartN: 2, Start: 261 * mb, Size: 64<<30 - 262*mb, FSType: "LVM2_member"},
			{Name: "sdb", Kind: linuxdisk.KindDisk, Size: 32 << 30, PTType: "gpt", Serial: "QM00002"},
			{Name: "sdb1", Kind: linuxdisk.KindPart, Parents: []string{"sdb"}, PartN: 1, Start: mb, Size: 32<<30 - 2*mb, FSType: "LVM2_member"},
			{Name: "dm-0", Kind: linuxdisk.KindLVM, Parents: []string{"sda2", "sdb1"}, FSType: "ext4", UUID: "0f3c7d6e", Mounts: []linuxdisk.Mount{{Target: "/", Root: "/"}}},
		},
		Groups: []linuxdisk.VolumeGroup{{Name: "vg0", UUID: "g1", PVs: []linuxdisk.PhysicalVolume{{Device: "sda2", UUID: "p1"}, {Device: "sdb1", UUID: "p2"}}, LVs: []linuxdisk.LogicalVolume{{Name: "root", Device: "dm-0"}}}},
	}
	recs := map[string][]byte{
		"sfdisk/sda.dump": []byte("label: gpt\ndevice: /dev/sda\n\n/dev/sda1 : start=2048, size=532480, type=C12A7328-F81F-11D2-BA4B-00A0C93EC93B\n/dev/sda2 : start=534528, size=133681152, type=E6D6D379-F507-44C2-A23C-238F2A3DF928\n"),
		"sfdisk/sdb.dump": []byte("label: gpt\ndevice: /dev/sdb\n\n/dev/sdb1 : start=2048, size=67102720, type=E6D6D379-F507-44C2-A23C-238F2A3DF928\n"),
		"lvm/vg0.vg":      []byte("vg0 {\n}\n"),
	}
	for name, v := range map[string]any{linuxdisk.RecordStack: stack, linuxdisk.RecordPlan: linuxdisk.PlanSet(stack), linuxdisk.RecordFiles: []linuxdisk.FileSnapshot{{ID: "5f2c9d1e", Path: "/", Bytes: 280 << 20}}} {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		recs[name] = b
	}
	files := map[string]string{"linux.mode": linuxdisk.ModeFiles, "linux.name": "Debian GNU/Linux 13 (trixie)"}
	img := rescue.Image{ID: "img-span", Host: "bv-1a2b3c4d5e6f", SetID: "set3", SetName: "Debian", At: time.Unix(1_765_000_000, 0), Stored: []int64{300 << 20, 100 << 20}, Disks: []diskimage.Layout{
		{Identity: diskimage.Identity{Serial: "QM00001", Model: "QEMU HARDDISK", Bus: "sata", Size: 64 << 30, Sector: 512}, Scheme: "gpt", System: files, Partitions: []diskimage.Partition{
			{Index: 1, Start: mb, Size: 260 * mb, Role: diskimage.RoleESP, FS: "vfat", Mount: "/boot/efi"},
			{Index: 2, Start: 261 * mb, Size: 64<<30 - 262*mb, Role: diskimage.RoleData, FS: "lvm"},
		}},
		{Identity: diskimage.Identity{Serial: "QM00002", Model: "QEMU HARDDISK", Bus: "sata", Size: 32 << 30, Sector: 512}, Scheme: "gpt", System: files, Partitions: []diskimage.Partition{
			{Index: 1, Start: mb, Size: 32<<30 - 2*mb, Role: diskimage.RoleData, FS: "lvm"},
		}},
	}}
	return img, recs
}

func TestTheStickRestoresAnImageThatSpansTwoDisksOntoADiskForEach(t *testing.T) {
	img, recs := spanningImage(t)
	cat := &fakeCatalog{images: map[string][]rescue.Image{"rest:https://tower:8000/files": {img}}, records: recs, written: []byte("GPT")}
	root := computer(t)
	root.file(t, "sys/firmware/efi/fw_platform_size", "64\n")
	r := &fakeRunner{}
	s := newService(t, root, r, cat, nil, fakeProbe{"rest:https://tower:8000/files": "pw"})
	targets := map[string]*memTarget{}
	s.OpenTarget = func(dev diskimage.BlockDevice, want diskimage.Identity, typed string, need int64) (diskimage.Target, error) {
		if err := diskimage.CheckTarget(dev, want, typed, diskimage.Usage{}, need); err != nil {
			return nil, err
		}
		targets[dev.Name] = &memTarget{id: dev.Identity}
		return targets[dev.Name], nil
	}
	ctx := context.Background()
	if _, err := s.Find(ctx, "rest", map[string]string{"url": "https://tower:8000/files", "password": "pw"}); err != nil {
		t.Fatal(err)
	}

	ask := rescue.RestoreAsk{Image: "img-span", Source: "sata-QM00001", Target: "nvme-S7KH"}
	if _, err := s.Plan(ctx, ask); err == nil || !strings.Contains(err.Error(), "2 disks") {
		t.Fatalf("a plan without a disk for sdb: %v", err)
	}
	for _, other := range []string{"nvme-S7KH", "0408"} {
		ask.Others = []rescue.DiskPair{{Source: "sata-QM00002", Target: other}}
		if _, err := s.Plan(ctx, ask); err == nil {
			t.Errorf("sdb planned onto %s", other)
		}
	}
	ask.Others = []rescue.DiskPair{{Source: "sata-QM00002", Target: "WD01"}}
	p, err := s.Plan(ctx, ask)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Image.Together {
		t.Error("the image's disks are not marked to come back together")
	}
	if len(p.Others) != 1 || p.Others[0].Source.ID != "sata-QM00002" || p.Others[0].Target.ID != "WD01" || len(p.Others[0].Steps) != 1 {
		t.Fatalf("the other disk is planned as %+v", p.Others)
	}

	ask.Typed = "samsung ssd 990 evo plus 2tb"
	job, err := s.Start(ctx, ask)
	if err != nil {
		t.Fatal(err)
	}
	h := s.Handler(http.NotFoundHandler(), nil, "", nil)
	var got struct{ Job rescue.JobView }
	deadline := time.Now().Add(5 * time.Second)
	for got.Job.Phase != "done" && got.Job.Phase != "failed" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
		get(t, h, "/api/disks/restore/"+job.ID, &got)
	}
	if got.Job.Phase != "done" {
		t.Fatalf("the restore ended as %+v", got.Job)
	}
	for _, dev := range []string{"nvme0n1", "sdb"} {
		if tg := targets[dev]; tg == nil || string(tg.data) != "GPT" || !tg.closed {
			t.Errorf("%s holds %+v", dev, tg)
		}
	}
	for _, want := range []string{"/dev/nvme0n1", "/dev/sdb", "vgcfgrestore"} {
		if !r.ranWith(want) {
			t.Errorf("did not run %q:\n%s", want, strings.Join(r.ran, "\n"))
		}
	}
}
