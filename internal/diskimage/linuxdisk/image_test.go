package linuxdisk

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
)

// systemStack is a disk with an ESP and an ext4 root, both mounted, of a
// system that boots with grub.
func systemStack() Stack {
	return Stack{
		System: map[string]string{"linux.bootloader": "grub", "linux.grub-efi": "x86_64-efi", "linux.initramfs": "initramfs-tools"},
		Devices: []Device{
			{Name: "sda", Kind: KindDisk, Size: 200 * mib, PTType: "gpt"},
			{Name: "sda1", Kind: KindPart, Parents: []string{"sda"}, PartN: 1, Start: mib, Size: mib, PartType: espType, FSType: "vfat", UUID: "AB12-CD34", Mounts: []Mount{{Target: "/boot/efi", Root: "/"}}},
			{Name: "sda2", Kind: KindPart, Parents: []string{"sda"}, PartN: 2, Start: 2 * mib, Size: 64 * mib, FSType: "ext4", UUID: "0f3c7d6e-3b8a-4e43-9a4c-2b1f6f0e7a11", Mounts: []Mount{{Target: "/", Root: "/"}}},
		},
	}
}

func imageRecords(t *testing.T, s Stack, files []FileSnapshot) map[string][]byte {
	t.Helper()
	recs := map[string][]byte{
		"sfdisk/sda.dump": []byte("label: gpt\ndevice: /dev/sda\n\n/dev/sda1 : start=2048, size=2048, type=C12A7328-F81F-11D2-BA4B-00A0C93EC93B\n/dev/sda2 : start=4096, size=131072, type=0FC63DAF-8483-4772-8E79-3D69C47D8E44\n"),
	}
	for name, v := range map[string]any{RecordStack: s, RecordPlan: PlanSet(s), RecordFiles: files} {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		recs[name] = b
	}
	if files == nil {
		delete(recs, RecordFiles)
	}
	return recs
}

func TestReadImageTellsALinuxImageFromOthers(t *testing.T) {
	if _, ok, err := ReadImage(map[string][]byte{"other": nil}); ok || err != nil {
		t.Fatalf("an image without a stack reads as Linux: %v %v", ok, err)
	}
	snaps := []FileSnapshot{{ID: "5f2c9d1e", Path: "/", Bytes: 4 << 20}}
	im, ok, err := ReadImage(imageRecords(t, systemStack(), snaps))
	if !ok || err != nil {
		t.Fatalf("ReadImage = %v %v", ok, err)
	}
	if im.Plan.Mode != ModeFiles || !slices.Equal(im.Files, snaps) || len(im.Stack.Disks()) != 1 {
		t.Fatalf("image = %+v", im)
	}
}

func TestReadImageRefusesAFileModeImageWithoutItsFiles(t *testing.T) {
	_, _, err := ReadImage(imageRecords(t, systemStack(), nil))
	if err == nil || !strings.Contains(err.Error(), "files") {
		t.Fatalf("err = %v", err)
	}
	_, _, err = ReadImage(imageRecords(t, systemStack(), []FileSnapshot{}))
	if err == nil {
		t.Fatal("an image with fewer snapshots than file sets reads fine")
	}
}

func TestRestoreImageRebuildsTheDiskAndBringsEveryFileSetBack(t *testing.T) {
	s := systemStack()
	im, _, err := ReadImage(imageRecords(t, s, []FileSnapshot{{ID: "5f2c9d1e", Path: "/", Bytes: 4 << 20}}))
	if err != nil {
		t.Fatal(err)
	}
	live := Stack{Devices: []Device{
		{Name: "vda", Kind: KindDisk, Size: 200 * mib},
		{Name: "vda2", Kind: KindPart, Parents: []string{"vda"}, PartN: 2, FSType: "ext4", UUID: s.Devices[2].UUID},
		{Name: "vdb", Kind: KindDisk, Size: 400 * mib},
	}}
	var ran []string
	var restored []string
	var phases []string
	notes, err := RestoreImage(context.Background(), ImageRestore{
		Image: im, Targets: map[string]string{"sda": "vdb"}, Live: live, Mount: "/run/restore",
		Run: func(_ context.Context, _ []byte, name string, args ...string) error {
			ran = append(ran, name+" "+strings.Join(args, " "))
			return nil
		},
		Files: func(_ context.Context, snap FileSnapshot, target string, progress func(float64)) error {
			progress(0.5)
			restored = append(restored, snap.ID+":"+snap.Path+" -> "+target)
			return nil
		},
		Progress: func(phase string, done float64) {
			if len(phases) == 0 || phases[len(phases)-1] != phase {
				phases = append(phases, phase)
			}
			if done < 0 || done > 1 {
				t.Errorf("%s at %v", phase, done)
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(restored, []string{"5f2c9d1e:/ -> /run/restore"}) {
		t.Errorf("restored %v", restored)
	}
	joined := strings.Join(ran, "\n")
	if !strings.Contains(joined, "sfdisk --no-reread --no-tell-kernel --wipe never --wipe-partitions never /dev/vdb") {
		t.Errorf("no partition table written onto the target:\n%s", joined)
	}
	if !strings.Contains(joined, "mkfs.ext4 -F -q -U ") || strings.Contains(joined, "-U "+s.Devices[2].UUID) {
		t.Errorf("the root file system keeps a UUID another disk holds:\n%s", joined)
	}
	if !strings.Contains(joined, "grub-install --target=x86_64-efi") {
		t.Errorf("the boot loader was not written again:\n%s", joined)
	}
	if !slices.Equal(phases, []string{"files", "boot"}) {
		t.Errorf("phases %v", phases)
	}
	if !slices.ContainsFunc(notes, func(n Note) bool { return n.Code == NoteFirmwareFallback }) {
		t.Errorf("notes %v", notes)
	}
}

// spanningStack is a system whose root lies on a volume group over a
// partition of each of two disks.
func spanningStack() Stack {
	return Stack{
		System: map[string]string{"linux.bootloader": "grub", "linux.grub-efi": "x86_64-efi", "linux.initramfs": "initramfs-tools"},
		Devices: []Device{
			{Name: "sda", Kind: KindDisk, Size: 200 * mib, PTType: "gpt"},
			{Name: "sda1", Kind: KindPart, Parents: []string{"sda"}, PartN: 1, Start: mib, Size: 199 * mib, FSType: "LVM2_member"},
			{Name: "sdb", Kind: KindDisk, Size: 100 * mib, PTType: "gpt"},
			{Name: "sdb1", Kind: KindPart, Parents: []string{"sdb"}, PartN: 1, Start: mib, Size: 99 * mib, FSType: "LVM2_member"},
			{Name: "dm-0", Kind: KindLVM, Parents: []string{"sda1", "sdb1"}, FSType: "ext4", UUID: "0f3c7d6e", Mounts: []Mount{{Target: "/", Root: "/"}}},
		},
		Groups: []VolumeGroup{{Name: "vg0", UUID: "g1", PVs: []PhysicalVolume{{Device: "sda1", UUID: "p1"}, {Device: "sdb1", UUID: "p2"}}, LVs: []LogicalVolume{{Name: "root", Device: "dm-0"}}}},
	}
}

func TestRestoreImageRebuildsAGroupThatSpansTwoDisksOntoTheirTargets(t *testing.T) {
	s := spanningStack()
	recs := imageRecords(t, s, []FileSnapshot{{ID: "5f2c9d1e", Path: "/", Bytes: 4 << 20}})
	recs["sfdisk/sdb.dump"] = []byte("label: gpt\ndevice: /dev/sdb\n\n/dev/sdb1 : start=2048, size=202752, type=E6D6D379-F507-44C2-A23C-238F2A3DF928\n")
	recs["lvm/vg0.vg"] = []byte("vg0 {\n}\n")
	im, _, err := ReadImage(recs)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := im.Secrets(); err != nil {
		t.Fatalf("an image over two disks: %v", err)
	}
	live := Stack{Devices: []Device{{Name: "vdb", Kind: KindDisk, Size: 400 * mib}, {Name: "vdc", Kind: KindDisk, Size: 200 * mib}}}
	var ran []string
	run := func(_ context.Context, _ []byte, name string, args ...string) error {
		ran = append(ran, name+" "+strings.Join(args, " "))
		return nil
	}
	files := func(context.Context, FileSnapshot, string, func(float64)) error { return nil }
	o := ImageRestore{Image: im, Targets: map[string]string{"sda": "vdb"}, Live: live, Mount: "/run/restore", Run: run, Files: files}
	if _, err := RestoreImage(context.Background(), o); err == nil || !strings.Contains(err.Error(), "sdb") {
		t.Fatalf("a restore without a disk for sdb: %v", err)
	}
	o.Targets["sdb"] = "vdc"
	if _, err := RestoreImage(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(ran, "\n")
	for _, want := range []string{"/dev/vdb", "/dev/vdc", "vgcfgrestore"} {
		if !strings.Contains(joined, want) {
			t.Errorf("no %s among:\n%s", want, joined)
		}
	}
}

// encryptedStack is systemStack with its root inside a LUKS container.
func encryptedStack() Stack {
	s := systemStack()
	s.Devices[2].FSType, s.Devices[2].Mounts = "crypto_LUKS", nil
	s.Devices = append(s.Devices, Device{Name: "dm-0", Kind: KindCrypt, Parents: []string{"sda2"}, FSType: "ext4", UUID: "9d0e", Mounts: []Mount{{Target: "/", Root: "/"}}})
	s.Crypts = []Crypt{{Device: "sda2", UUID: "c7a1", Type: "luks2"}}
	return s
}

func TestAnEncryptedFileModeImageNamesThePassphrasesItNeeds(t *testing.T) {
	s := encryptedStack()
	im := Image{Stack: s, Plan: PlanSet(s), Records: map[string][]byte{"sfdisk/sda.dump": nil, "luks/c7a1.img": []byte("header")}}
	got, err := im.Secrets()
	if err != nil {
		t.Fatal(err)
	}
	if want := []Secret{{Kind: SecretLUKS, ID: "c7a1", Name: "/"}}; !slices.Equal(got, want) {
		t.Fatalf("secrets %+v, want %+v", got, want)
	}
	plain := systemStack()
	if got, err := (Image{Stack: plain, Plan: PlanSet(plain), Records: map[string][]byte{"sfdisk/sda.dump": nil}}).Secrets(); err != nil || len(got) != 0 {
		t.Fatalf("an image without encryption asks for %+v: %v", got, err)
	}
}

func TestCheckKeysOpensEachLUKSHeaderOfTheImageWithItsPassphrase(t *testing.T) {
	s := encryptedStack()
	im := Image{Stack: s, Plan: PlanSet(s), Records: map[string][]byte{"sfdisk/sda.dump": nil, "luks/c7a1.img": []byte("header")}}
	dir := t.TempDir()
	var cmds []string
	right := func(_ context.Context, stdin []byte, name string, args ...string) error {
		cmds = append(cmds, name+" "+strings.Join(args[:len(args)-1], " "))
		if b, err := os.ReadFile(args[len(args)-1]); err != nil || string(b) != "header" {
			t.Errorf("the header handed to %s reads %q: %v", name, b, err)
		}
		if string(stdin) != "pw" {
			return errors.New("exit status 2")
		}
		return nil
	}
	if err := CheckKeys(context.Background(), im, map[string][]byte{"c7a1": []byte("pw")}, dir, right); err != nil {
		t.Fatal(err)
	}
	if want := []string{"cryptsetup open --test-passphrase --key-file -"}; !slices.Equal(cmds, want) {
		t.Errorf("ran %q", cmds)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("the header stays behind in %s", dir)
	}
	err := CheckKeys(context.Background(), im, map[string][]byte{"*": []byte("wrong")}, dir, right)
	if !errors.As(err, new(PassphraseError)) || !strings.Contains(err.Error(), "holds /") {
		t.Errorf("a wrong passphrase: %v", err)
	}
	if err := CheckKeys(context.Background(), im, nil, dir, right); !errors.As(err, new(PassphraseError)) {
		t.Errorf("a missing passphrase: %v", err)
	}
}

func TestCheckZFSLoadsTheModuleOnlyForAnImageWithAPool(t *testing.T) {
	var ran []string
	run := func(_ context.Context, _ []byte, name string, args ...string) error {
		ran = append(ran, name+" "+strings.Join(args, " "))
		return errors.New("modprobe: ERROR: could not insert 'zfs': Key was rejected by service")
	}
	if err := CheckZFS(context.Background(), Image{Stack: systemStack()}, run); err != nil || len(ran) > 0 {
		t.Fatalf("an image without a pool: %v, ran %v", err, ran)
	}
	s := systemStack()
	s.Pools = []Pool{{Name: "rpool", Vdevs: []Vdev{{Devices: []string{"sda2"}}}}}
	err := CheckZFS(context.Background(), Image{Stack: s}, run)
	if !errors.Is(err, ErrNoZFS) || !strings.Contains(err.Error(), "Key was rejected") || !slices.Equal(ran, []string{"modprobe zfs"}) {
		t.Fatalf("err = %v, ran %v", err, ran)
	}
}
