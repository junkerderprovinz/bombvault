//go:build imagelab

package bootdrill

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/diskimagetest"
	"github.com/junkerderprovinz/bombvault/internal/virshcli"
)

// These tests start virtual machines with KVM, QEMU and libvirt as root: they
// run on a throwaway CI runner, never on a workstation.

const labURI = "qemu:///system"

func labOnly(t *testing.T) {
	t.Helper()
	if os.Getenv("BV_BOOTLAB") != "1" || os.Geteuid() != 0 {
		t.Skip("runs only as root in the boot lab")
	}
}

func sh(t *testing.T, script string) string {
	t.Helper()
	out, err := exec.Command("sh", "-ec", script).CombinedOutput() //nolint:gosec // G204: the lab's own scripts
	if err != nil {
		t.Fatalf("%s\n%s%v", script, out, err)
	}
	return strings.TrimSpace(string(out))
}

// uefiDisk is a GPT disk whose ESP holds a GRUB that runs script.
func uefiDisk(t *testing.T, dir, name, script string) diskimage.ImageFile {
	t.Helper()
	cfg, efi, esp := filepath.Join(dir, name+".cfg"), filepath.Join(dir, name+".efi"), filepath.Join(dir, name+".esp")
	if err := os.WriteFile(cfg, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	sh(t, "grub-mkstandalone -O x86_64-efi --fonts= --locales= --themes= -o "+efi+" boot/grub/grub.cfg="+cfg)
	sh(t, "mkfs.fat -C "+esp+" 32768 >/dev/null && mmd -i "+esp+" ::/EFI ::/EFI/BOOT && mcopy -i "+esp+" "+efi+" ::/EFI/BOOT/BOOTX64.EFI")
	fat, err := os.ReadFile(esp) //nolint:gosec // G304: the lab's own file
	if err != nil {
		t.Fatal(err)
	}
	img := make([]byte, 48<<20)
	diskimagetest.WriteGPT(img, []diskimagetest.Part{{First: 2048, Last: 2048 + int64(len(fat))/512 - 1, Type: diskimagetest.TypeESP, Name: "EFI system partition"}})
	copy(img[2048*512:], fat)
	p := filepath.Join(dir, name+".img")
	if err := os.WriteFile(p, img, 0o600); err != nil {
		t.Fatal(err)
	}
	return diskimage.ImageFile{Path: p, Identity: diskimage.Identity{Serial: strings.ToUpper(name), Model: "Lab Disk", Sector: 512}}
}

func backUp(t *testing.T, dir string, img diskimage.ImageFile) (*diskimagetest.Repo, string) {
	t.Helper()
	src := diskimage.ImageSource{Images: []diskimage.ImageFile{img}}
	ids, err := src.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	repo := diskimagetest.NewRepo()
	_, err = diskimage.Backup(context.Background(), diskimage.BackupOptions{
		SetID: "lab", Source: src, Disks: ids, Repo: repo,
		StageDir: filepath.Join(dir, "stage-"+img.Identity.Serial), CacheDir: filepath.Join(dir, "cache-"+img.Identity.Serial),
	})
	if err != nil {
		t.Fatal(err)
	}
	id, _ := repo.Latest()
	return repo, id
}

// assertNoMachineLeft checks that no domain, NVRAM, QEMU process or file of
// a start test outlives it.
func assertNoMachineLeft(t *testing.T, work string) {
	t.Helper()
	if left, err := os.ReadDir(work); err != nil || len(left) != 0 {
		t.Errorf("files left in the work folder: %v, %v", left, err)
	}
	if out := sh(t, "virsh -c "+labURI+" list --all --name"); strings.Contains(out, "bombvault-boot-") {
		t.Errorf("a domain is left: %s", out)
	}
	if out := sh(t, "ls /var/lib/libvirt/qemu/nvram/ 2>/dev/null || true"); strings.Contains(out, "bombvault-boot-") {
		t.Errorf("an NVRAM is left: %s", out)
	}
	if out, _ := exec.Command("pgrep", "-af", "bombvault-boot-").Output(); len(out) > 0 {
		t.Errorf("a machine still runs: %s", out)
	}
}

func TestALabStartTestSeesAGoodStartAndALoop(t *testing.T) {
	labOnly(t)
	dir := t.TempDir()
	good := uefiDisk(t, dir, "good", "set timeout=0\necho \"BombVault start test: up and waiting\"\nsleep 3600\n")
	loop := uefiDisk(t, dir, "loop", "set timeout=0\necho \"BombVault start test: going round\"\nreboot\n")
	type image struct {
		repo *diskimagetest.Repo
		snap string
	}
	images := map[string]image{}
	for _, img := range []diskimage.ImageFile{good, loop} {
		repo, snap := backUp(t, dir, img)
		images[img.Identity.Serial] = image{repo, snap}
	}

	// libvirt's qemu user has to reach the disk files, which a test's own
	// temporary folder does not let it.
	work := "/var/lib/libvirt/images/bootlab"
	if err := os.MkdirAll(work, 0o711); err != nil { //nolint:gosec // G301: libvirt's qemu user walks through
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(work) })

	local, err := Local()
	if err != nil {
		t.Fatalf("QEMU here: %v", err)
	}
	lv, err := NewLibvirt(context.Background(), virshcli.New(labURI), func(p string) (string, error) { return p, nil })
	if err != nil {
		t.Fatalf("libvirt here: %v", err)
	}
	watch := Watch{Timeout: 4 * time.Minute, Poll: time.Second, Settle: 10 * time.Second, Resets: 3, Window: 2 * time.Minute}
	out := os.Getenv("BV_BOOTLAB_OUT")

	for _, r := range []Runner{local, lv} {
		for _, c := range []struct {
			disk string
			want string
		}{{"GOOD", Started}, {"LOOP", Loops}} {
			t.Run(r.Name()+"/"+strings.ToLower(c.disk), func(t *testing.T) {
				ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
				defer cancel()
				img := images[c.disk]
				start := time.Now()
				res, err := Run(ctx, Options{Repo: img.repo, Snapshot: img.snap, Dir: work, Runner: r, MemoryMiB: 512, Watch: watch})
				t.Logf("%s after %s: %s %s, %d resets, %d bytes of screen", r.Name(), time.Since(start).Round(time.Second), res.Outcome, res.Reason, res.Resets, len(res.Screenshot))
				if out != "" && len(res.Screenshot) > 0 {
					_ = os.WriteFile(filepath.Join(out, r.Name()+"-"+strings.ToLower(c.disk)+".png"), res.Screenshot, 0o644) //nolint:gosec // G306: a CI artifact
				}
				if err != nil {
					t.Fatal(err)
				}
				if res.Outcome != c.want {
					t.Errorf("outcome %q, want %q", res.Outcome, c.want)
				}
				if c.want == Started {
					f, err := decodeFrame(res.Screenshot)
					if err != nil || f.blank {
						t.Errorf("the screenshot of a good start is empty: %v", err)
					}
				}
				assertNoMachineLeft(t, work)
			})
		}
	}
}
