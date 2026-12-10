package linuxdisk

import (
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

func TestRestoreRefusesAnAttachedVolumeGroupOfTheSameName(t *testing.T) {
	s := probe577(t)
	sel, _ := s.Select([]string{"loop0", "loop1"})
	_, err := PlanRestore(sel, PlanSet(sel), RestoreOptions{
		Targets: map[string]string{"loop0": "/dev/vdb", "loop1": "/dev/vdc"}, Mount: "/m",
		Keys:  map[string][]byte{"*": []byte("pw")},
		Taken: Taken{Groups: []string{"labvg"}},
	})
	if err == nil || !strings.Contains(err.Error(), "labvg") {
		t.Fatalf("err = %v", err)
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
