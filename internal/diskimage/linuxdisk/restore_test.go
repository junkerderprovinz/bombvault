package linuxdisk

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func cmdLines(steps []Step) []string {
	var out []string
	for _, s := range steps {
		switch s.Kind {
		case StepRun:
			out = append(out, strings.Join(s.Cmd, " "))
		case StepBlocks:
			out = append(out, "blocks "+s.Disk+" -> "+s.Target)
		case StepFiles:
			out = append(out, "files "+s.Target)
		case StepFixup:
			out = append(out, "fixup "+s.Root)
		}
	}
	return out
}

func indexOf(t *testing.T, lines []string, prefix string) int {
	t.Helper()
	for i, l := range lines {
		if strings.HasPrefix(l, prefix) {
			return i
		}
	}
	t.Fatalf("no step starts with %q in\n%s", prefix, strings.Join(lines, "\n"))
	return -1
}

func restore577(t *testing.T, opts RestoreOptions) (RestorePlan, []string) {
	t.Helper()
	s := probe577(t)
	sel, err := s.Select([]string{"loop0", "loop1"})
	if err != nil {
		t.Fatal(err)
	}
	p := PlanSet(sel)
	if opts.Targets == nil {
		opts.Targets = map[string]string{"loop0": "/dev/vdb", "loop1": "/dev/nvme1n1"}
	}
	if opts.Records == nil {
		opts.Records = map[string][]byte{
			"sfdisk/loop0.dump": []byte("label: gpt\nlabel-id: 4A96\ndevice: /dev/loop0\nunit: sectors\nlast-lba: 4194270\n\n/dev/loop0p1 : start=2048, size=2048, type=21686148-6449-6E6F-744E-656564454649\n"),
			"sfdisk/loop1.dump": []byte("label: gpt\ndevice: /dev/loop1\n\n/dev/loop1p1 : start=2048, size=2093056, type=0FC63DAF-8483-4772-8E79-3D69C47D8E44\n"),
			"lvm/labvg.vg":      []byte("labvg {\n}\n"),
		}
		for _, c := range sel.Crypts {
			opts.Records["luks/"+c.UUID+".img"] = []byte("header")
		}
	}
	rp, err := PlanRestore(sel, p, opts)
	if err != nil {
		t.Fatal(err)
	}
	return rp, cmdLines(rp.Steps)
}

func TestRestoreRebuildsTheStackFromTheBottom(t *testing.T) {
	_, lines := restore577(t, RestoreOptions{Mount: "/mnt/restore", Keys: map[string][]byte{"*": []byte("pw")}})
	order := []string{
		"blocks loop0 -> /dev/vdb",
		"sfdisk --no-reread --no-tell-kernel --wipe never --wipe-partitions never /dev/vdb",
		"pvcreate --force --force --yes --uuid aF07dN-Tgox-3KYH-HwgW-9Uqr-kfDo-TriJcA --restorefile @lvm/labvg.vg /dev/vdb3",
		"vgcfgrestore --file @lvm/labvg.vg labvg",
		"vgchange --activate y labvg",
		"cryptsetup luksHeaderRestore --batch-mode /dev/labvg/root --header-backup-file @luks/",
		"cryptsetup open --key-file - /dev/labvg/root labroot",
		"mkfs.ext4 -F -q -U b22e2046",
		"mount /dev/mapper/labroot /mnt/restore/mnt/r",
		"files /mnt/restore/mnt/r",
	}
	last := -1
	for _, want := range order {
		i := indexOf(t, lines, want)
		if i <= last {
			t.Fatalf("%q comes before what it needs:\n%s", want, strings.Join(lines, "\n"))
		}
		last = i
	}
}

func TestRestoreRecreatesFileSystemsWithTheirUUIDAndLabel(t *testing.T) {
	_, lines := restore577(t, RestoreOptions{Mount: "/mnt/restore", Keys: map[string][]byte{"*": []byte("pw")}})
	indexOf(t, lines, "mkfs.ext4 -F -q -U b22e2046-f2bd-4c00-a235-9fb76bb3a0a6 -L root /dev/mapper/labroot")
	xfs := lines[indexOf(t, lines, "mkfs.xfs")]
	if !strings.Contains(xfs, "-m uuid=") || !strings.Contains(xfs, "-L var") {
		t.Fatalf("xfs: %s", xfs)
	}
	btrfs := lines[indexOf(t, lines, "mkfs.btrfs")]
	if !strings.Contains(btrfs, "-L home") || !strings.Contains(btrfs, "/dev/mapper/labhome") {
		t.Fatalf("btrfs: %s", btrfs)
	}
}

func TestRestoreMountsParentsBeforeChildren(t *testing.T) {
	_, lines := restore577(t, RestoreOptions{Mount: "/mnt/restore", Keys: map[string][]byte{"*": []byte("pw")}})
	root := indexOf(t, lines, "mount /dev/mapper/labroot /mnt/restore/mnt/r")
	rootFiles := indexOf(t, lines, "files /mnt/restore/mnt/r")
	varMount := indexOf(t, lines, "mount /dev/mapper/labvar /mnt/restore/mnt/r/var")
	if root > rootFiles || rootFiles > varMount {
		t.Fatalf("order:\n%s", strings.Join(lines, "\n"))
	}
}

func TestRestoreRewritesTheSfdiskDumpForTheTarget(t *testing.T) {
	rp, _ := restore577(t, RestoreOptions{Mount: "/m", Keys: map[string][]byte{"*": []byte("pw")}, Sizes: map[string]int64{"loop0": 4 << 30}})
	for _, s := range rp.Steps {
		if s.Kind == StepRun && s.Cmd[0] == "sfdisk" && s.Cmd[len(s.Cmd)-1] == "/dev/vdb" {
			in := string(s.Stdin)
			if strings.Contains(in, "/dev/loop0") || !strings.Contains(in, "/dev/vdb1 :") {
				t.Fatalf("dump not moved to the target:\n%s", in)
			}
			if strings.Contains(in, "last-lba") {
				t.Fatalf("a larger disk keeps the old end:\n%s", in)
			}
			return
		}
	}
	t.Fatal("no sfdisk step")
}

func TestRestoreNamesPartitionsTheWayTheKernelDoes(t *testing.T) {
	for disk, want := range map[string]string{"/dev/sda": "/dev/sda3", "/dev/nvme0n1": "/dev/nvme0n1p3", "/dev/loop7": "/dev/loop7p3", "/dev/mmcblk0": "/dev/mmcblk0p3"} {
		if got := PartPath(disk, 3); got != want {
			t.Errorf("PartPath(%s) = %s, want %s", disk, got, want)
		}
	}
}

func TestRestoreFormatsLUKSAfreshWithoutAHeader(t *testing.T) {
	s := probe577(t)
	sel, _ := s.Select([]string{"loop1"})
	rp, err := PlanRestore(sel, PlanSet(sel), RestoreOptions{
		Targets: map[string]string{"loop1": "/dev/sdc"}, Mount: "/m",
		Records: map[string][]byte{"sfdisk/loop1.dump": []byte("label: gpt\n")},
		Keys:    map[string][]byte{"*": []byte("new")},
	})
	if err != nil {
		t.Fatal(err)
	}
	lines := cmdLines(rp.Steps)
	f := lines[indexOf(t, lines, "cryptsetup luksFormat")]
	if !strings.Contains(f, "--uuid "+sel.Crypts[0].UUID) || !strings.Contains(f, "--type luks2") || !strings.HasSuffix(f, "/dev/sdc1 -") {
		t.Fatalf("luksFormat: %s", f)
	}
}

func TestRestoreGivesANewUUIDWhenTheOldOneIsTakenAndFixesTheSystem(t *testing.T) {
	rp, lines := restore577(t, RestoreOptions{
		Mount: "/mnt/restore", Keys: map[string][]byte{"*": []byte("pw")},
		Taken:   Taken{UUIDs: []string{"b22e2046-f2bd-4c00-a235-9fb76bb3a0a6"}},
		NewUUID: func() string { return "11111111-2222-3333-4444-555555555555" },
	})
	indexOf(t, lines, "mkfs.ext4 -F -q -U 11111111-2222-3333-4444-555555555555")
	if rp.Changed["b22e2046-f2bd-4c00-a235-9fb76bb3a0a6"] != "11111111-2222-3333-4444-555555555555" {
		t.Fatalf("changed = %+v", rp.Changed)
	}
	if !slices.ContainsFunc(rp.Steps, func(s Step) bool { return s.Kind == StepFixup }) {
		t.Fatal("no fix-up step")
	}
	init := lines[indexOf(t, lines, "chroot /mnt/restore/mnt/r mkinitcpio -P")]
	if init == "" {
		t.Fatal("initramfs not rebuilt")
	}
}

func TestRestoreLeavesRandomKeySwapToTheBoot(t *testing.T) {
	s := Stack{
		Devices: []Device{
			{Name: "sda", Kind: KindDisk, PTType: "gpt", Size: 10 * gib},
			{Name: "sda1", Kind: KindPart, Parents: []string{"sda"}, PartN: 1, Size: gib, FSType: "ext4", UUID: "u1", Mounts: []Mount{{Target: "/", Root: "/"}}},
			{Name: "sda2", Kind: KindPart, Parents: []string{"sda"}, PartN: 2, Size: gib, PartUUID: "p2"},
		},
		Crypttab: []CrypttabEntry{{Name: "cswap", Device: "PARTUUID=p2", Key: "/dev/urandom", Options: []string{"swap"}}},
	}
	rp, err := PlanRestore(s, PlanSet(s), RestoreOptions{Targets: map[string]string{"sda": "/dev/sdb"}, Mount: "/m", Records: map[string][]byte{"sfdisk/sda.dump": []byte("label: gpt\n")}})
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range cmdLines(rp.Steps) {
		if strings.Contains(l, "sdb2") && !strings.HasPrefix(l, "udevadm wait") {
			t.Fatalf("random-key swap touched: %s", l)
		}
	}
}

func TestRestoreNeedsATargetForEveryDisk(t *testing.T) {
	s := probe577(t)
	sel, _ := s.Select([]string{"loop0", "loop1"})
	if _, err := PlanRestore(sel, PlanSet(sel), RestoreOptions{Targets: map[string]string{"loop0": "/dev/vdb"}, Mount: "/m"}); err == nil {
		t.Fatal("a disk without a target passed")
	}
}

func TestRestoreWaitsForEveryNewPartitionBeforeUsingIt(t *testing.T) {
	_, lines := restore577(t, RestoreOptions{Mount: "/mnt/restore", Keys: map[string][]byte{"*": []byte("pw")}})
	table := indexOf(t, lines, "sfdisk --no-reread --no-tell-kernel --wipe never --wipe-partitions never /dev/vdb")
	update := indexOf(t, lines, "partx --update /dev/vdb")
	wait := indexOf(t, lines, "udevadm wait --settle --timeout=60 /dev/vdb1 /dev/vdb2 /dev/vdb3")
	pv := indexOf(t, lines, "pvcreate")
	if table > update || update > wait || wait > pv {
		t.Fatalf("partition table %d, update %d, wait %d, first use %d", table, update, wait, pv)
	}
}

func TestRestoreUnmountsWhatItMountedEvenWhenItFails(t *testing.T) {
	rp, _ := restore577(t, RestoreOptions{Mount: "/mnt/restore", Keys: map[string][]byte{"*": []byte("pw")}})
	clean := cmdLines(rp.Cleanup)
	if clean[0] != "umount --recursive /mnt/restore/mnt/r" {
		t.Fatalf("cleanup starts with %q:\n%s", clean[0], strings.Join(clean, "\n"))
	}
	for _, l := range clean[1:] {
		if strings.HasPrefix(l, "umount") {
			t.Errorf("a mount below the root is unmounted on its own: %s", l)
		}
	}
}

// biosSystem is a system disk set up for both firmwares, the way cloud
// images come: a BIOS boot partition, an ESP that is not mounted and a root
// file system.
func biosSystem() Stack {
	return Stack{
		Devices: []Device{
			{Name: "sda", Kind: KindDisk, PTType: "gpt", Size: 10 * gib},
			{Name: "sda1", Kind: KindPart, Parents: []string{"sda"}, PartN: 1, Size: mib, PartType: TypeBIOSBoot},
			{Name: "sda2", Kind: KindPart, Parents: []string{"sda"}, PartN: 2, Size: 100 * mib, PartType: TypeESP, FSType: "vfat", UUID: "ABCD-1234", PartUUID: "esp-part"},
			{Name: "sda3", Kind: KindPart, Parents: []string{"sda"}, PartN: 3, Size: 9 * gib, FSType: "ext4", UUID: "root-uuid", Mounts: []Mount{{Target: "/", Root: "/"}}},
		},
		Fstab:  []FstabEntry{{Spec: "PARTUUID=esp-part", Target: "/boot/efi", Type: "vfat"}},
		System: map[string]string{"linux.bootloader": "grub", "linux.initramfs": "initramfs-tools"},
	}
}

// restoreWithNewUUID restores s onto /dev/vdc while its root UUID is taken.
func restoreWithNewUUID(t *testing.T, s Stack, firmwareEntry bool) (RestorePlan, []string) {
	t.Helper()
	rp, err := PlanRestore(s, PlanSet(s), RestoreOptions{
		Targets: map[string]string{"sda": "/dev/vdc"}, Mount: "/m",
		Records:       map[string][]byte{"sfdisk/sda.dump": []byte("label: gpt\n")},
		Taken:         Taken{UUIDs: []string{"root-uuid"}},
		NewUUID:       func() string { return "new-uuid" },
		FirmwareEntry: firmwareEntry,
	})
	if err != nil {
		t.Fatal(err)
	}
	return rp, cmdLines(rp.Steps)
}

func TestRestoreRepairsTheBootOfASystemWithANewUUID(t *testing.T) {
	_, lines := restoreWithNewUUID(t, biosSystem(), false)
	order := []string{
		"mkfs.ext4 -F -q -U new-uuid /dev/vdc3",
		"files /m",
		"mount --bind /dev /m/dev",
		"mount /dev/vdc2 /m/boot/efi",
		"fixup /m",
		"chroot /m update-initramfs -u -k all",
		"chroot /m grub-mkconfig -o /boot/grub/grub.cfg",
		"chroot /m grub-install --target=i386-pc /dev/vdc",
	}
	last := -1
	for _, want := range order {
		i := indexOf(t, lines, want)
		if i <= last {
			t.Fatalf("%q comes too early in\n%s", want, strings.Join(lines, "\n"))
		}
		last = i
	}
}

func TestRestoreRecreatesNestedBtrfsSubvolumesAndNamesWhatTheImageLacks(t *testing.T) {
	s := nestedBtrfs()
	rp, err := PlanRestore(s, PlanSet(s), RestoreOptions{
		Targets: map[string]string{"sda": "/dev/vdc"}, Mount: "/m",
		Records: map[string][]byte{"sfdisk/sda.dump": []byte("label: gpt\n")},
	})
	if err != nil {
		t.Fatal(err)
	}
	lines := cmdLines(rp.Steps)
	order := []string{
		"btrfs subvolume create /m.btrfs-6f1c2e9a/@",
		"btrfs subvolume create /m.btrfs-6f1c2e9a/@home",
		"mkdir -p /m.btrfs-6f1c2e9a/@home/alice",
		"btrfs subvolume create /m.btrfs-6f1c2e9a/@home/alice/project",
		"files /m",
		"mount -o subvol=/@home/alice/project /dev/vdc1 /m/home/alice/project",
		"files /m/home/alice/project",
	}
	last := -1
	for _, want := range order {
		i := slices.Index(lines, want)
		if i <= last {
			t.Fatalf("%q missing or too early in\n%s", want, strings.Join(lines, "\n"))
		}
		last = i
	}
	if len(rp.Notes) != 1 || rp.Notes[0].Code != NoteSubvolumesLeftOut ||
		!strings.Contains(rp.Notes[0].Text, "/@/.snapshots/1/snapshot") || !strings.Contains(rp.Notes[0].Text, "/@data") {
		t.Fatalf("notes %+v", rp.Notes)
	}
	// The screens word the note themselves, so it hands them what it names.
	if args := rp.Notes[0].Args; !strings.HasPrefix(args["device"], "/dev/") || args["subvolumes"] != "/@/.snapshots/1/snapshot, /@data" {
		t.Fatalf("note args %+v", args)
	}
}

func uefiSystem() Stack {
	s := biosSystem()
	s.System["linux.grub-efi"] = "x86_64-efi"
	return s
}

func TestRestoreWritesTheUEFIBootLoaderAndItsFirmwareEntryOnTheMachineItself(t *testing.T) {
	rp, lines := restoreWithNewUUID(t, uefiSystem(), true)
	order := []string{
		"mount -t sysfs sysfs /m/sys",
		"mount /dev/vdc2 /m/boot/efi",
		"mount -t efivarfs efivarfs /m/sys/firmware/efi/efivars",
		"fixup /m",
		"chroot /m grub-mkconfig -o /boot/grub/grub.cfg",
		"chroot /m grub-install --target=i386-pc /dev/vdc",
		"chroot /m grub-install --target=x86_64-efi --efi-directory=/boot/efi --no-nvram",
		"chroot /m grub-install --target=x86_64-efi --efi-directory=/boot/efi",
	}
	last := -1
	for _, want := range order {
		i := slices.Index(lines, want)
		if i <= last {
			t.Fatalf("%q missing or too early in\n%s", want, strings.Join(lines, "\n"))
		}
		last = i
	}
	if entry := rp.Steps[len(rp.Steps)-2]; !entry.Optional || !slices.Contains(entry.Cmd, "--efi-directory=/boot/efi") || slices.Contains(entry.Cmd, "--no-nvram") {
		t.Fatalf("the firmware entry is not an optional step of its own: %+v", entry)
	}
	if len(rp.Notes) != 0 {
		t.Fatalf("notes %+v", rp.Notes)
	}
}

func TestRestoreLeavesTheFirmwareEntryToTheFallbackPathOnAnotherMachine(t *testing.T) {
	rp, lines := restoreWithNewUUID(t, uefiSystem(), false)
	if !slices.Contains(lines, "chroot /m grub-install --target=x86_64-efi --efi-directory=/boot/efi --no-nvram") {
		t.Fatalf("no UEFI boot loader written without touching the firmware in\n%s", strings.Join(lines, "\n"))
	}
	if slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, "efivarfs") }) {
		t.Fatal("the firmware variables of this machine were mounted")
	}
	if len(rp.Notes) != 1 || rp.Notes[0].Code != NoteFirmwareFallback || !strings.Contains(rp.Notes[0].Text, "BOOTX64.EFI") {
		t.Fatalf("notes %+v", rp.Notes)
	}
	// A grub of its own in the fallback path still looks for the old UUID.
	if !strings.Contains(rp.Notes[0].Text, "--removable") {
		t.Fatalf("the note leaves out the old UUID in the fallback path: %s", rp.Notes[0].Text)
	}
	s := uefiSystem()
	kept, err := PlanRestore(s, PlanSet(s), RestoreOptions{
		Targets: map[string]string{"sda": "/dev/vdc"}, Mount: "/m",
		Records: map[string][]byte{"sfdisk/sda.dump": []byte("label: gpt\n")}, OtherHardware: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(kept.Notes, func(n Note) bool { return n.Code == NoteFirmwareFallback })
	if i < 0 || strings.Contains(kept.Notes[i].Text, "--removable") {
		t.Fatalf("with every UUID kept: %+v", kept.Notes)
	}
}

func TestRestoreLeavesTheUEFIBootLoaderAloneWithoutGrubsEFIModules(t *testing.T) {
	_, lines := restoreWithNewUUID(t, biosSystem(), true)
	if slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, "x86_64-efi") || strings.Contains(l, "efivarfs") }) {
		t.Fatalf("UEFI boot loader written for a system that cannot build one:\n%s", strings.Join(lines, "\n"))
	}
}

func TestRestoreKeepsTheBootCodeWhenEveryUUIDStays(t *testing.T) {
	s := biosSystem()
	rp, err := PlanRestore(s, PlanSet(s), RestoreOptions{
		Targets: map[string]string{"sda": "/dev/vdc"}, Mount: "/m",
		Records: map[string][]byte{"sfdisk/sda.dump": []byte("label: gpt\n")},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range cmdLines(rp.Steps) {
		if strings.Contains(l, "grub-install") || strings.HasPrefix(l, "fixup") {
			t.Fatalf("boot repaired though nothing changed: %s", l)
		}
	}
}

func restoreZFSLab(t *testing.T, opts RestoreOptions) (RestorePlan, []string) {
	t.Helper()
	all := probeZFSLab(t)
	s, err := all.Select([]string{"loop0", "loop1", "loop2"})
	if err != nil {
		t.Fatal(err)
	}
	opts.Targets = map[string]string{"loop0": "/dev/vdb", "loop1": "/dev/vdc", "loop2": "/dev/vdd"}
	opts.Mount = "/m"
	opts.Records = map[string][]byte{}
	for _, d := range []string{"loop0", "loop1", "loop2"} {
		opts.Records["sfdisk/"+d+".dump"] = []byte("label: gpt\n")
	}
	rp, err := PlanRestore(s, PlanSet(s), opts)
	if err != nil {
		t.Fatal(err)
	}
	return rp, cmdLines(rp.Steps)
}

func TestRestoreCreatesThePoolWithItsVdevsAndDatasets(t *testing.T) {
	rp, lines := restoreZFSLab(t, RestoreOptions{Keys: map[string][]byte{"*": []byte("pw")}})
	order := []string{
		"zpool create -f -R /m -o autotrim=on -o comment=lab -O compression=lz4 -O mountpoint=/mnt/z labzfs mirror /dev/vdb1 /dev/vdc1 log /dev/vdd1",
		"zfs unmount labzfs",
		"zfs create -u -o compression=zstd labzfs/home",
		"zfs create -u -o recordsize=16384 labzfs/home/alice",
		"zfs create -u -o mountpoint=legacy labzfs/legacy",
		"zfs create -u -o canmount=off labzfs/off",
		"zfs create -u -o encryption=aes-256-gcm -o keyformat=passphrase -o keylocation=prompt labzfs/secret",
		"zfs create -V 67108864 -o refreservation=70254592 labzfs/vol",
		"udevadm wait --settle --timeout=60 /dev/zvol/labzfs/vol",
		"blocks labzfs/vol -> /dev/zvol/labzfs/vol",
		"zfs mount labzfs",
		"files /m/mnt/z",
		"mount -t zfs labzfs/legacy /m/mnt/legacy",
		"files /m/mnt/legacy",
		"zfs mount labzfs/home",
		"zfs mount labzfs/home/alice",
	}
	last := -1
	for _, want := range order {
		i := slices.Index(lines, want)
		if i < 0 {
			t.Fatalf("no step %q in\n%s", want, strings.Join(lines, "\n"))
		}
		if i <= last {
			t.Fatalf("%q comes too early in\n%s", want, strings.Join(lines, "\n"))
		}
		last = i
	}
	for _, s := range rp.Steps {
		if l := strings.Join(s.Cmd, " "); strings.HasPrefix(l, "zfs create") && strings.HasSuffix(l, "labzfs/secret") && string(s.Stdin) != "pw" {
			t.Errorf("the encrypted dataset is created without its key")
		}
	}
	clean := cmdLines(rp.Cleanup)
	unmount := slices.IndexFunc(clean, func(l string) bool { return strings.HasPrefix(l, "umount --recursive /m/mnt/z") })
	export := slices.Index(clean, "zpool export labzfs")
	if unmount < 0 || export < unmount {
		t.Fatalf("cleanup:\n%s", strings.Join(clean, "\n"))
	}
}

func TestRestoreNeedsTheKeyOfAnEncryptedDataset(t *testing.T) {
	all := probeZFSLab(t)
	s, _ := all.Select([]string{"loop0", "loop1", "loop2"})
	_, err := PlanRestore(s, PlanSet(s), RestoreOptions{
		Targets: map[string]string{"loop0": "/dev/vdb", "loop1": "/dev/vdc", "loop2": "/dev/vdd"}, Mount: "/m",
		Records: map[string][]byte{"sfdisk/loop0.dump": nil, "sfdisk/loop1.dump": nil, "sfdisk/loop2.dump": nil},
	})
	if err == nil || !strings.Contains(err.Error(), "labzfs/secret") {
		t.Fatalf("err = %v", err)
	}
}

func TestRestoreNamesTheEncryptedDatasetsItNeedsAKeyFor(t *testing.T) {
	rp, _ := restoreZFSLab(t, RestoreOptions{Keys: map[string][]byte{"*": []byte("pw")}})
	if want := []Secret{{Kind: SecretZFS, ID: "labzfs/secret", Name: "labzfs/secret"}}; !slices.Equal(rp.Secrets, want) {
		t.Fatalf("secrets %+v, want %+v", rp.Secrets, want)
	}
}

func TestRestoreOpensALUKSContainerThatHoldsAVolumeGroup(t *testing.T) {
	s := systemStack()
	s.Devices[2].FSType, s.Devices[2].Mounts = "crypto_LUKS", nil
	s.Devices = append(s.Devices,
		Device{Name: "dm-0", Kind: KindCrypt, Parents: []string{"sda2"}, FSType: "LVM2_member"},
		Device{Name: "dm-1", Kind: KindLVM, Parents: []string{"dm-0"}, FSType: "ext4", UUID: "9d0e", Mounts: []Mount{{Target: "/", Root: "/"}}},
	)
	s.Crypts = []Crypt{{Device: "sda2", Mapper: "dm_crypt-0", UUID: "c7a1", Type: "luks2"}}
	s.Groups = []VolumeGroup{{Name: "ubuntu-vg", PVs: []PhysicalVolume{{Device: "dm-0", UUID: "pv0"}}, LVs: []LogicalVolume{{Name: "root", Device: "dm-1", Size: 32 * mib}}}}
	p := PlanSet(s)
	p.Mode = ModeFiles
	rp, err := PlanRestore(s, p, RestoreOptions{
		Targets: map[string]string{"sda": "/dev/vdb"}, Mount: "/m", Keys: map[string][]byte{"c7a1": []byte("pw")},
		Records: map[string][]byte{"sfdisk/sda.dump": nil, "lvm/ubuntu-vg.vg": nil, "luks/c7a1.img": []byte("header")},
	})
	if err != nil {
		t.Fatal(err)
	}
	lines := cmdLines(rp.Steps)
	order := []string{
		"cryptsetup luksHeaderRestore --batch-mode /dev/vdb2",
		"cryptsetup open --key-file - /dev/vdb2 dm_crypt-0",
		"pvcreate --force --force --yes --uuid pv0 --restorefile @lvm/ubuntu-vg.vg /dev/mapper/dm_crypt-0",
		"vgcfgrestore --file @lvm/ubuntu-vg.vg ubuntu-vg",
		"mkfs.ext4",
	}
	last := -1
	for _, want := range order {
		i := indexOf(t, lines, want)
		if i <= last {
			t.Fatalf("%q comes too early in\n%s", want, strings.Join(lines, "\n"))
		}
		last = i
	}
	if want := []Secret{{Kind: SecretLUKS, ID: "c7a1", Name: "/"}}; !slices.Equal(rp.Secrets, want) {
		t.Errorf("secrets %+v, want %+v", rp.Secrets, want)
	}
}

// zfsRootSystem boots from a pool: grub and the kernels on an ext4 /boot,
// the root file system a dataset of rpool.
func zfsRootSystem() Stack {
	return Stack{
		Devices: []Device{
			{Name: "sda", Kind: KindDisk, PTType: "gpt", Size: 10 * gib},
			{Name: "sda1", Kind: KindPart, Parents: []string{"sda"}, PartN: 1, Size: mib, PartType: TypeBIOSBoot},
			{Name: "sda2", Kind: KindPart, Parents: []string{"sda"}, PartN: 2, Size: 100 * mib, PartType: TypeESP, FSType: "vfat", UUID: "ABCD-1234", PartUUID: "esp-part"},
			{Name: "sda3", Kind: KindPart, Parents: []string{"sda"}, PartN: 3, Size: gib, FSType: "ext4", UUID: "boot-uuid", Mounts: []Mount{{Target: "/boot", Root: "/"}}},
			{Name: "sda4", Kind: KindPart, Parents: []string{"sda"}, PartN: 4, Size: 8 * gib, FSType: "zfs_member", Label: "rpool"},
		},
		Pools: []Pool{{Name: "rpool", Vdevs: []Vdev{{Devices: []string{"sda4"}}}, Props: map[string]string{"ashift": "12"}, Datasets: []Dataset{
			{Name: "rpool", Type: "filesystem", Mountpoint: "/", Props: map[string]string{"canmount": "off", "mountpoint": "/"}},
			{Name: "rpool/ROOT", Type: "filesystem", Mountpoint: "none", Props: map[string]string{"canmount": "off", "mountpoint": "none"}},
			{Name: "rpool/ROOT/debian", Type: "filesystem", Mountpoint: "/", Target: "/", Props: map[string]string{"canmount": "noauto", "mountpoint": "/"}},
			{Name: "rpool/home", Type: "filesystem", Mountpoint: "/home", Target: "/home"},
		}}},
		Fstab: []FstabEntry{{Spec: "UUID=boot-uuid", Target: "/boot", Type: "ext4"}, {Spec: "PARTUUID=esp-part", Target: "/boot/efi", Type: "vfat"}},
		System: map[string]string{
			"linux.bootloader": "grub", "linux.initramfs": "initramfs-tools", "linux.grub-efi": "x86_64-efi",
			"linux.zpool-cache": "etc/zfs/zpool.cache",
		},
	}
}

func TestRestoreOfASystemOnZFSRefreshesItsPoolCacheAndBoot(t *testing.T) {
	s := zfsRootSystem()
	rp, err := PlanRestore(s, PlanSet(s), RestoreOptions{
		Targets: map[string]string{"sda": "/dev/vdc"}, Mount: "/m",
		Records: map[string][]byte{"sfdisk/sda.dump": []byte("label: gpt\n")},
	})
	if err != nil {
		t.Fatal(err)
	}
	lines := cmdLines(rp.Steps)
	order := []string{
		"zpool create -f -R /m -o cachefile=/m.zpool.cache -o ashift=12 -O canmount=off -O mountpoint=/ rpool /dev/vdc4",
		"zfs mount rpool/ROOT/debian",
		"files /m",
		"mount /dev/vdc3 /m/boot",
		"files /m/boot",
		"zfs mount rpool/home",
		"mount --bind /dev /m/dev",
		"mount /dev/vdc2 /m/boot/efi",
		"cp /m.zpool.cache /m/etc/zfs/zpool.cache",
		"chroot /m update-initramfs -u -k all",
		"chroot /m grub-mkconfig -o /boot/grub/grub.cfg",
		"chroot /m grub-install --target=i386-pc /dev/vdc",
		"chroot /m grub-install --target=x86_64-efi --efi-directory=/boot/efi --no-nvram",
	}
	last := -1
	for _, want := range order {
		i := slices.Index(lines, want)
		if i <= last {
			t.Fatalf("%q missing or too early in\n%s", want, strings.Join(lines, "\n"))
		}
		last = i
	}
	clean := cmdLines(rp.Cleanup)
	export, rm := slices.Index(clean, "zpool export rpool"), slices.Index(clean, "rm -f /m.zpool.cache")
	if export < 0 || rm < export {
		t.Fatalf("cleanup:\n%s", strings.Join(clean, "\n"))
	}
}

// restoreOnOtherHardware restores s onto /dev/vdc, every UUID kept, for a
// machine other than the one it was imaged on.
func restoreOnOtherHardware(t *testing.T, s Stack) (RestorePlan, []string) {
	t.Helper()
	rp, err := PlanRestore(s, PlanSet(s), RestoreOptions{
		Targets: map[string]string{"sda": "/dev/vdc"}, Mount: "/m",
		Records:       map[string][]byte{"sfdisk/sda.dump": []byte("label: gpt\n")},
		OtherHardware: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return rp, cmdLines(rp.Steps)
}

func TestRestoreOnOtherHardwareBuildsAnInitramfsWithEveryStorageDriver(t *testing.T) {
	rp, lines := restoreOnOtherHardware(t, biosSystem())
	conf := indexOf(t, lines, "chroot /m tee /etc/initramfs-tools/conf.d/zz-bombvault-generic")
	if got := string(rp.Steps[conf].Stdin); got != "MODULES=most\n" {
		t.Fatalf("the initramfs is built with %q", got)
	}
	if indexOf(t, lines, "chroot /m update-initramfs -u -k all") < conf {
		t.Fatal("the initramfs is rebuilt before it is told to carry every driver")
	}
	if !slices.ContainsFunc(rp.Cleanup, func(s Step) bool {
		return slices.Equal(s.Cmd, []string{"rm", "-f", "/m/etc/initramfs-tools/conf.d/zz-bombvault-generic"})
	}) {
		t.Fatal("the setting stays in the restored system")
	}
	if !slices.ContainsFunc(rp.Notes, func(n Note) bool { return n.Code == NoteOtherHardware }) {
		t.Fatalf("notes = %+v", rp.Notes)
	}

	s := biosSystem()
	s.System["linux.initramfs"] = "dracut"
	_, lines = restoreOnOtherHardware(t, s)
	indexOf(t, lines, "chroot /m dracut --regenerate-all --force --no-hostonly")
	s.System["linux.initramfs"] = "mkinitcpio"
	_, lines = restoreOnOtherHardware(t, s)
	indexOf(t, lines, "chroot /m mkinitcpio -P -- -S autodetect")
}

func TestRestoreOnOtherHardwareSaysSoWhenItCannotRebuildTheInitramfs(t *testing.T) {
	s := biosSystem()
	s.System["linux.initramfs"] = "booster"
	rp, _ := restoreOnOtherHardware(t, s)
	if !slices.ContainsFunc(rp.Notes, func(n Note) bool { return n.Code == NoteInitramfsKept }) {
		t.Fatalf("notes = %+v", rp.Notes)
	}
}

func TestRestoreOnOtherHardwareLeavesADiskWithoutTheSystemAlone(t *testing.T) {
	s := biosSystem()
	s.Devices[3].Mounts = []Mount{{Target: "/srv", Root: "/"}}
	rp, lines := restoreOnOtherHardware(t, s)
	for _, l := range lines {
		if strings.HasPrefix(l, "chroot") {
			t.Fatalf("a data disk gets boot repair: %s", l)
		}
	}
	if len(rp.Notes) != 0 {
		t.Fatalf("notes = %+v", rp.Notes)
	}
}

// counter hands out UUIDs that count up, so a test can name each one.
func counter() func() string {
	n := 0
	return func() string {
		n++
		return fmt.Sprintf("%08x-0000-4000-8000-%012x", n, n)
	}
}

func TestRestoreRenamesAVolumeGroupWhoseNameIsTakenAndGivesItNewIDs(t *testing.T) {
	meta := "contents = \"Text Format Volume Group\"\n\nlabvg {\n\tid = \"fBH5cY-fMwT-aqbH-QBWK-jwq0-2gjw-2nVyV4\"\n\tphysical_volumes {\n\t\tpv0 {\n\t\t\tid = \"aF07dN-Tgox-3KYH-HwgW-9Uqr-kfDo-TriJcA\"\n\t\t}\n\t}\n}\n"
	records := map[string][]byte{"sfdisk/loop0.dump": []byte("label: gpt\n"), "sfdisk/loop1.dump": []byte("label: gpt\n"), "lvm/labvg.vg": []byte(meta)}
	s := probe577(t)
	sel, _ := s.Select([]string{"loop0", "loop1"})
	for _, c := range sel.Crypts {
		records["luks/"+c.UUID+".img"] = []byte("header")
	}
	rp, lines := restore577(t, RestoreOptions{
		Mount: "/mnt/restore", Keys: map[string][]byte{"*": []byte("pw")}, Records: records,
		Taken:   Taken{Groups: []string{"labvg"}, PVs: []string{"aF07dN-Tgox-3KYH-HwgW-9Uqr-kfDo-TriJcA"}},
		NewUUID: counter(),
	})
	newPV := "000000-0200-0040-0080-0000-0000-000002"
	if wipe, create := indexOf(t, lines, "wipefs --all --quiet /dev/vdb3"), indexOf(t, lines, "pvcreate --force --force --yes --uuid "+newPV+" --restorefile @lvm/labvg_restored.vg /dev/vdb3"); wipe > create {
		t.Error("the old label, a duplicate of the attached group's, stays until after pvcreate")
	}
	indexOf(t, lines, "vgcfgrestore --file @lvm/labvg_restored.vg labvg_restored")
	indexOf(t, lines, "vgchange --activate y labvg_restored")
	indexOf(t, lines, "cryptsetup luksHeaderRestore --batch-mode /dev/labvg_restored/root")
	got := string(rp.Records["lvm/labvg_restored.vg"])
	if !strings.Contains(got, "\nlabvg_restored {\n") || !strings.Contains(got, `id = "`+newPV+`"`) || strings.Contains(got, "fBH5cY") || strings.Contains(got, "aF07dN") {
		t.Errorf("the metadata of the renamed group:\n%s", got)
	}
	if !slices.Contains(rp.Renamed, Rename{Kind: RenameGroup, From: "labvg", To: "labvg_restored"}) {
		t.Errorf("renamed = %+v", rp.Renamed)
	}
	if !slices.ContainsFunc(rp.Notes, func(n Note) bool {
		return n.Code == NoteGroupRenamed && n.Args["from"] == "labvg" && n.Args["to"] == "labvg_restored"
	}) {
		t.Errorf("notes = %+v", rp.Notes)
	}
	if !slices.ContainsFunc(rp.Steps, func(s Step) bool { return s.Kind == StepFixup }) {
		t.Error("the system isn't pointed at the new name")
	}
	if clean := cmdLines(rp.Cleanup); !slices.Contains(clean, "vgchange --activate n labvg_restored") {
		t.Errorf("cleanup:\n%s", strings.Join(clean, "\n"))
	}
}

func TestRestoreSwitchesOffAGroupTheCopiedLabelsCompletedBeforeItsVolumesComeBack(t *testing.T) {
	rp, lines := restore577(t, RestoreOptions{Mount: "/mnt/restore", Keys: map[string][]byte{"*": []byte("pw")}})
	off := indexOf(t, lines, "vgchange --activate n labvg")
	wipe := indexOf(t, lines, "wipefs --all --quiet /dev/vdb3")
	create := indexOf(t, lines, "pvcreate ")
	if off > wipe || wipe > create {
		t.Errorf("the group goes off at %d and its labels go at %d, both before pvcreate at %d", off, wipe, create)
	}
	if !slices.ContainsFunc(rp.Steps, func(s Step) bool { return strings.Join(s.Cmd, " ") == "vgchange --activate n labvg" && s.Optional }) {
		t.Error("a group that udev left off fails the restore")
	}
}

func TestRestoreRenamesAPoolWhoseNameIsTaken(t *testing.T) {
	s := zfsRootSystem()
	s.Pools[0].Props["bootfs"] = "rpool/ROOT/debian"
	rp, err := PlanRestore(s, PlanSet(s), RestoreOptions{
		Targets: map[string]string{"sda": "/dev/vdc"}, Mount: "/m",
		Records: map[string][]byte{"sfdisk/sda.dump": []byte("label: gpt\n")},
		Taken:   Taken{Pools: []string{"rpool", "rpool_restored"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	lines := cmdLines(rp.Steps)
	for _, want := range []string{
		"zpool create -f -R /m -o cachefile=/m.zpool.cache -o ashift=12 -O canmount=off -O mountpoint=/ rpool_restored2 /dev/vdc4",
		"zfs create -u -o canmount=noauto -o mountpoint=/ rpool_restored2/ROOT/debian",
		"zpool set bootfs=rpool_restored2/ROOT/debian rpool_restored2",
		"zfs mount rpool_restored2/ROOT/debian",
		"zfs mount rpool_restored2/home",
	} {
		indexOf(t, lines, want)
	}
	if !slices.Contains(rp.Renamed, Rename{Kind: RenamePool, From: "rpool", To: "rpool_restored2"}) {
		t.Errorf("renamed = %+v", rp.Renamed)
	}
	if !slices.ContainsFunc(rp.Notes, func(n Note) bool { return n.Code == NotePoolRenamed && n.Args["to"] == "rpool_restored2" }) {
		t.Errorf("notes = %+v", rp.Notes)
	}
	if clean := cmdLines(rp.Cleanup); !slices.Contains(clean, "zpool export rpool_restored2") {
		t.Errorf("cleanup:\n%s", strings.Join(clean, "\n"))
	}
}

func TestABlockImageStillRefusesAVolumeGroupWhoseNameIsTaken(t *testing.T) {
	s := probe577(t)
	sel, _ := s.Select([]string{"loop0", "loop1"})
	p := PlanSet(sel)
	p.Mode = ModeBlock
	_, err := PlanRestore(sel, p, RestoreOptions{
		Targets: map[string]string{"loop0": "/dev/vdb", "loop1": "/dev/vdc"}, Mount: "/m",
		Records: map[string][]byte{"lvm/labvg.vg": []byte("labvg {\n}\n")},
		Taken:   Taken{Groups: []string{"labvg"}},
	})
	if err == nil || !strings.Contains(err.Error(), "labvg") {
		t.Fatalf("err = %v", err)
	}
}

func TestRestoreCreatesAnArrayOverItsMembersBeforeItsFileSystem(t *testing.T) {
	run, root := fakeMachine(t, "md")
	s, err := Probe(t.Context(), run, root, ProbeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	rp, err := PlanRestore(s, PlanSet(s), RestoreOptions{
		Mount:   "/mnt/restore",
		Targets: map[string]string{"vda": "/dev/sdc", "vdb": "/dev/sdd"},
		Records: map[string][]byte{
			"sfdisk/vda.dump": []byte("label: gpt\n\n/dev/vda1 : start=2048, size=4192256, type=A19D880F-05FC-4D3B-A006-743F0F84911E\n"),
			"sfdisk/vdb.dump": []byte("label: gpt\n\n/dev/vdb1 : start=2048, size=4192256, type=A19D880F-05FC-4D3B-A006-743F0F84911E\n"),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	lines := cmdLines(rp.Steps)
	create := indexOf(t, lines, "mdadm --create /dev/md/md127 --run --level=raid1 --raid-devices=2 --metadata=1.2 --uuid=5d9a0b8e:3c1f2a77:9e410c2b:7a1d6f30 --homehost=lab --name=0 /dev/sdc1 /dev/sdd1")
	mkfs := indexOf(t, lines, "mkfs.ext4 -F -q -U c0ffee00-1111-4222-8333-444455556666 -L labmd /dev/md/md127")
	if create > mkfs || create < indexOf(t, lines, "sfdisk --no-reread --no-tell-kernel --wipe never --wipe-partitions never /dev/sdd") {
		t.Fatalf("order:\n%s", strings.Join(lines, "\n"))
	}
	if strings.Count(strings.Join(lines, "\n"), "mdadm --create") != 1 {
		t.Errorf("the array is made more than once:\n%s", strings.Join(lines, "\n"))
	}
	if !slices.ContainsFunc(cmdLines(rp.Cleanup), func(l string) bool { return l == "mdadm --stop /dev/md/md127" }) {
		t.Errorf("cleanup %v", cmdLines(rp.Cleanup))
	}
}
