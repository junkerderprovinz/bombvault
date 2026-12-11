package diskimage_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/diskimagetest"
)

// testVolume is a file system from testdata, made by the file system lab.
func testVolume(t *testing.T, name string) []byte {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", name+".img.gz")) //nolint:gosec // G304: a volume of testdata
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

type volumePart struct {
	typ  [16]byte
	data []byte
}

// volumeDisk is a GPT disk holding vols one after another.
func volumeDisk(t *testing.T, vols ...volumePart) diskimage.ImageFile {
	t.Helper()
	size := int64(1 << 20)
	for _, v := range vols {
		size += int64(len(v.data))
	}
	img := make([]byte, size+(1<<20))
	var parts []diskimagetest.Part
	first := int64(2048)
	for _, v := range vols {
		last := first + int64(len(v.data))/512 - 1
		parts = append(parts, diskimagetest.Part{First: first, Last: last, Type: v.typ, Name: "part"})
		copy(img[first*512:], v.data)
		first = last + 1
	}
	diskimagetest.WriteGPT(img, parts)
	path := filepath.Join(t.TempDir(), "disk.img")
	if err := os.WriteFile(path, img, 0o600); err != nil {
		t.Fatal(err)
	}
	return diskimage.ImageFile{Path: path, Identity: diskimage.Identity{Serial: "VOL1", Sector: 512}}
}

func checkDisk(t *testing.T, vols ...volumePart) ([]diskimage.CheckResult, error) {
	t.Helper()
	repo := newRepoRun(t, volumeDisk(t, vols...))
	id, _ := repo.Latest()
	return diskimage.Check(context.Background(), repo, id, 2)
}

// wantProblem fails unless err is a check failure with the given problem.
func wantProblem(t *testing.T, err error, problem string) {
	t.Helper()
	var f *diskimage.CheckFailure
	if !errors.As(err, &f) || f.Problem != problem {
		t.Fatalf("got %v, want a %s problem", err, problem)
	}
}

func TestCheckOpensTheRegistryOfAWindowsDisk(t *testing.T) {
	res, err := checkDisk(t, volumePart{diskimagetest.TypeESP, windowsESP(true)}, volumePart{diskimagetest.TypeBasicData, testVolume(t, "ntfs-windows")})
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 1 || !res[0].Boot || !res[0].Registry || res[0].FileTables != 1 {
		t.Errorf("result %+v, want the file table, the registry and the boot files checked", res)
	}
}

func TestCheckRefusesAWindowsDiskWithADamagedRegistry(t *testing.T) {
	_, err := checkDisk(t, volumePart{diskimagetest.TypeESP, windowsESP(true)}, volumePart{diskimagetest.TypeBasicData, testVolume(t, "ntfs-badhive")})
	wantProblem(t, err, diskimage.ProblemRegistry)
}

func TestCheckRefusesAnNTFSVolumeWhoseFileTableIsGone(t *testing.T) {
	vol := testVolume(t, "ntfs-windows")
	clusterSize := int64(vol[0x0B]) | int64(vol[0x0C])<<8
	clusterSize *= int64(vol[0x0D])
	mft := int64(vol[0x30]) | int64(vol[0x31])<<8 | int64(vol[0x32])<<16 | int64(vol[0x33])<<24
	clear(vol[mft*clusterSize : mft*clusterSize+16*1024])
	_, err := checkDisk(t, volumePart{diskimagetest.TypeBasicData, vol})
	wantProblem(t, err, diskimage.ProblemFileTable)
}

func linuxDisk(t *testing.T, root string, swap bool) []volumePart {
	vols := []volumePart{{diskimagetest.TypeESP, testVolume(t, "esp-linux")}, {diskimagetest.TypeLinux, testVolume(t, root)}}
	if swap {
		vols = append(vols, volumePart{diskimagetest.TypeLinuxSwap, testVolume(t, "swap")})
	}
	return vols
}

func TestCheckFindsWhatALinuxDiskStartsWith(t *testing.T) {
	res, err := checkDisk(t, linuxDisk(t, "ext4-root", true)...)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 1 || res[0].Kernel != "6.1.0-lab" || res[0].Mounts != 3 {
		t.Errorf("result %+v, want three fstab entries found and kernel 6.1.0-lab", res)
	}
}

func TestCheckRefusesALinuxDiskWhoseKernelHasNoInitramfs(t *testing.T) {
	_, err := checkDisk(t, linuxDisk(t, "ext4-noinitrd", true)...)
	wantProblem(t, err, diskimage.ProblemKernel)
}

func TestCheckRefusesAnFstabEntryNoFileSystemOfTheImageAnswers(t *testing.T) {
	_, err := checkDisk(t, linuxDisk(t, "ext4-root", false)...)
	wantProblem(t, err, diskimage.ProblemFstab)
	var f *diskimage.CheckFailure
	if errors.As(err, &f) && f.Subject != "UUID=0b7e2f4a-93c1-4d8e-a5f6-1c2d3e4f5a6b" {
		t.Errorf("subject %q, want the swap entry named", f.Subject)
	}
}

func TestAnExt4VolumeReadsItsFilesAndFolders(t *testing.T) {
	for _, name := range []string{"ext4-root", "ext2-root"} {
		t.Run(name, func(t *testing.T) { readsRootFiles(t, name) })
	}
}

func readsRootFiles(t *testing.T, name string) {
	v, err := diskimage.OpenExt4(bytes.NewReader(testVolume(t, name)), 0, 8<<20)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := v.ReadFile("/vmlinuz", 1<<20); err != nil || string(b) != "kernel" {
		t.Errorf("the link to the kernel reads %q, %v", b, err)
	}
	if v.UUID() != "6a1c3d55-0f39-4f9e-9a2b-5b0d6e7c8f10" {
		t.Errorf("uuid %q", v.UUID())
	}
	b, err := v.ReadFile("/etc/fstab", 1<<20)
	if err != nil || len(b) == 0 || string(b[:12]) != "# /etc/fstab" {
		t.Fatalf("fstab %q, %v", b, err)
	}
	names, err := v.Names("/boot")
	if err != nil || len(names) != 3 {
		t.Fatalf("boot holds %v, %v", names, err)
	}
	if _, err := v.ReadFile("/etc/missing", 1<<20); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing file gave %v", err)
	}
}
