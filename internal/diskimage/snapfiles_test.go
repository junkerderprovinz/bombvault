package diskimage_test

import (
	"bytes"
	"context"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/diskimagetest"
)

// backUpFiles writes files into a folder and backs it up into repo as a
// file set, returning the snapshot.
func backUpFiles(t *testing.T, repo *diskimagetest.Repo, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	b, err := repo.Backup(context.Background(), dir, "", []string{"disk-files:1"})
	if err != nil {
		t.Fatal(err)
	}
	return b.Summary.SnapshotID
}

func TestTheFilesOfASnapshotAreListedWalkedAndRead(t *testing.T) {
	repo := diskimagetest.NewRepo()
	id := backUpFiles(t, repo, map[string]string{"etc/fstab": "fstab", "etc/ssh/sshd_config": "ssh", "boot/vmlinuz-6.1": "kernel", "README": "hi"})
	fs := diskimage.OpenSnapshotFiles(context.Background(), repo, id, "/")

	top, more, err := fs.List("", "", 10)
	if err != nil || more {
		t.Fatal(err, more)
	}
	want := []diskimage.Entry{{Path: "boot", Dir: true}, {Path: "etc", Dir: true}, {Path: "README", Size: 2}}
	if !slices.Equal(top, want) {
		t.Errorf("the top lists %v, want %v", top, want)
	}
	etc, _, err := fs.List("etc", "", 10)
	if err != nil || !slices.Equal(etc, []diskimage.Entry{{Path: "etc/fstab", Size: 5}, {Path: "etc/ssh", Dir: true}}) {
		t.Errorf("etc lists %v, %v", etc, err)
	}
	if _, _, err := fs.List("var", "", 10); err == nil {
		t.Error("a folder the snapshot does not hold lists without an error")
	}

	var walked []string
	err = fs.Walk(func(e diskimage.Entry) error {
		walked = append(walked, e.Path)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range walked {
		if dir := path.Dir(e); dir != "." && slices.Index(walked, dir) > slices.Index(walked, e) {
			t.Errorf("%s is walked before its folder: %v", e, walked)
		}
	}
	if len(walked) != 7 {
		t.Errorf("walked %v, want four files and three folders", walked)
	}

	r, size, err := fs.Open("etc/ssh/sshd_config")
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(r)
	if err != nil || string(b) != "ssh" || size != 3 {
		t.Errorf("the file reads %q (%d bytes), %v", b, size, err)
	}
	if _, _, err := fs.Open("etc"); err == nil {
		t.Error("a folder opens as a file")
	}
}

// fileModeRoot is a Linux disk whose root partition is kept as files: its
// blocks are empty, and a file set holds the fstab and boot folder the
// root of the test volume holds.
func fileModeRoot(t *testing.T, repo *diskimagetest.Repo, root string) (diskimage.ImageFile, diskimage.FileRoot) {
	t.Helper()
	vol := testVolume(t, root)
	v, err := diskimage.OpenExt4(bytes.NewReader(vol), 0, int64(len(vol)))
	if err != nil {
		t.Fatal(err)
	}
	fstab, err := v.ReadFile("/etc/fstab", 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{"etc/fstab": string(fstab)}
	names, err := v.Names("/boot")
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		files["boot/"+n] = n
	}
	id := backUpFiles(t, repo, files)
	disk := volumeDisk(t,
		volumePart{diskimagetest.TypeESP, testVolume(t, "esp-linux")},
		volumePart{diskimagetest.TypeLinux, make([]byte, len(vol))},
		volumePart{diskimagetest.TypeLinuxSwap, testVolume(t, "swap")})
	return disk, diskimage.FileRoot{Mount: "/", Kind: "ext4", UUID: v.UUID(), Files: diskimage.OpenSnapshotFiles(context.Background(), repo, id, "/")}
}

func checkFileMode(t *testing.T, root string, gone bool) ([]diskimage.CheckResult, error) {
	t.Helper()
	files := diskimagetest.NewRepo()
	disk, fr := fileModeRoot(t, files, root)
	repo := newRepoRun(t, disk)
	id, _ := repo.Latest()
	if gone {
		if err := files.Forget(context.Background(), files.Order()); err != nil {
			t.Fatal(err)
		}
	}
	return diskimage.CheckWith(context.Background(), repo, id, diskimage.CheckOptions{
		Sample: 2,
		Files: func(_ context.Context, d diskimage.SnapshotDisk) ([]diskimage.FileRoot, error) {
			return []diskimage.FileRoot{fr}, nil
		},
	})
}

func TestCheckLooksIntoTheFilesOfARootKeptAsFiles(t *testing.T) {
	res, err := checkFileMode(t, "ext4-root", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 1 || res[0].Kernel != "6.1.0-lab" || res[0].Mounts != 3 || res[0].FileSets != 1 || res[0].Files == 0 {
		t.Errorf("result %+v, want three fstab entries, kernel 6.1.0-lab and the file set read", res)
	}
}

func TestCheckRefusesARootKeptAsFilesWhoseKernelHasNoInitramfs(t *testing.T) {
	_, err := checkFileMode(t, "ext4-noinitrd", false)
	wantProblem(t, err, diskimage.ProblemKernel)
}

func TestCheckRefusesAnImageWhoseFileSetIsGone(t *testing.T) {
	_, err := checkFileMode(t, "ext4-root", true)
	wantProblem(t, err, diskimage.ProblemFileSet)
}
