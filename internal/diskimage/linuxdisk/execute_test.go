package linuxdisk

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestApplyFixupPointsTheSystemAtTheNewUUIDs(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("etc/fstab", "UUID=aaaa-1111 / ext4 defaults 0 1\nUUID=keep /home ext4 defaults 0 2\n")
	write("etc/crypttab", "root UUID=BBBB-2222 none luks\n")
	write("boot/loader/entries/arch.conf", "options cryptdevice=UUID=bbbb-2222:root root=UUID=aaaa-1111 rw\n")
	write("etc/hostname", "aaaa-1111\n")
	err := ApplyFixup(root, map[string]string{"aaaa-1111": "cccc-3333", "bbbb-2222": "dddd-4444"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	read := func(rel string) string {
		b, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel))) //nolint:gosec // G304: under the test's own root
		return string(b)
	}
	if got := read("etc/fstab"); got != "UUID=cccc-3333 / ext4 defaults 0 1\nUUID=keep /home ext4 defaults 0 2\n" {
		t.Errorf("fstab:\n%s", got)
	}
	if got := read("etc/crypttab"); got != "root UUID=DDDD-4444 none luks\n" {
		t.Errorf("crypttab keeps the case it had:\n%s", got)
	}
	if got := read("boot/loader/entries/arch.conf"); !strings.Contains(got, "UUID=dddd-4444:root root=UUID=cccc-3333") {
		t.Errorf("boot entry:\n%s", got)
	}
	if got := read("etc/hostname"); got != "aaaa-1111\n" {
		t.Errorf("a file that names no disk changed: %q", got)
	}
}

func TestApplyFixupPointsTheSystemAtARenamedGroupAndPool(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"etc/fstab":                    "/dev/mapper/labvg-root / ext4 defaults 0 1\n/dev/labvg/home /home ext4 defaults 0 2\n/dev/mapper/labvg--old-data /data ext4 defaults 0 2\nrpool/var /var zfs defaults 0 0\n",
		"etc/default/grub":             "GRUB_CMDLINE_LINUX=\"rd.lvm.lv=labvg/root rd.lvm.vg=labvg resume=/dev/mapper/labvg-swap root=ZFS=rpool/ROOT/debian\"\n",
		"etc/zfs/zfs-list.cache/rpool": "rpool\t/\trpool/home\t/home\nrpoolx/a\t/a\n",
	}
	for rel, body := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	err := ApplyFixup(root, nil, []Rename{{Kind: RenameGroup, From: "labvg", To: "labvg_restored"}, {Kind: RenamePool, From: "rpool", To: "rpool_restored"}})
	if err != nil {
		t.Fatal(err)
	}
	read := func(rel string) string {
		b, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel))) //nolint:gosec // G304: under the test's own root
		return string(b)
	}
	if got := read("etc/fstab"); got != "/dev/mapper/labvg_restored-root / ext4 defaults 0 1\n/dev/labvg_restored/home /home ext4 defaults 0 2\n/dev/mapper/labvg--old-data /data ext4 defaults 0 2\nrpool_restored/var /var zfs defaults 0 0\n" {
		t.Errorf("fstab:\n%s", got)
	}
	if got := read("etc/default/grub"); got != "GRUB_CMDLINE_LINUX=\"rd.lvm.lv=labvg_restored/root rd.lvm.vg=labvg_restored resume=/dev/mapper/labvg_restored-swap root=ZFS=rpool_restored/ROOT/debian\"\n" {
		t.Errorf("grub defaults:\n%s", got)
	}
	if got := read("etc/zfs/zfs-list.cache/rpool_restored"); got != "rpool_restored\t/\trpool_restored/home\t/home\nrpoolx/a\t/a\n" {
		t.Errorf("the pool's mount cache: %q", got)
	}
	if _, err := os.Stat(filepath.Join(root, "etc/zfs/zfs-list.cache/rpool")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the cache under the old name stays: %v", err)
	}
}

func TestExecuteRunsTheStepsAndAlwaysCleansUp(t *testing.T) {
	rp := RestorePlan{
		Steps: []Step{
			{Kind: StepBlocks, Do: "blocks", Disk: "sda", Target: "/dev/sdb"},
			{Kind: StepRun, Do: "settle", Cmd: []string{"udevadm", "settle"}, Optional: true},
			{Kind: StepRun, Do: "restore", Cmd: []string{"vgcfgrestore", "--file", "@lvm/vg.vg", "vg"}},
			{Kind: StepRun, Do: "fails", Cmd: []string{"false"}},
			{Kind: StepFiles, Do: "never", Set: 0, Target: "/m"},
		},
		Cleanup: []Step{{Kind: StepRun, Do: "off", Cmd: []string{"vgchange", "-an"}}},
	}
	var ran []string
	var record string
	h := Hooks{
		Run: func(_ context.Context, _ []byte, name string, args ...string) error {
			ran = append(ran, name)
			switch name {
			case "udevadm", "false":
				return errors.New("exit 1")
			case "vgcfgrestore":
				b, err := os.ReadFile(args[1])
				if err != nil {
					return err
				}
				record = string(b)
			}
			return nil
		},
		Blocks: func(context.Context, string, string) error { ran = append(ran, "blocks"); return nil },
		Files:  func(context.Context, int, string) error { ran = append(ran, "files"); return nil },
	}
	err := Execute(context.Background(), rp, map[string][]byte{"lvm/vg.vg": []byte("vg {}")}, h)
	if err == nil || !strings.Contains(err.Error(), "fails") {
		t.Fatalf("err = %v", err)
	}
	if want := []string{"blocks", "udevadm", "vgcfgrestore", "false", "vgchange"}; !slices.Equal(ran, want) {
		t.Fatalf("ran %v, want %v", ran, want)
	}
	if record != "vg {}" {
		t.Fatalf("the record reached the step as %q", record)
	}
}
