package diskimage_test

import (
	"bytes"
	"errors"
	"io"
	"slices"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

func openTestFS(t *testing.T, name string) diskimage.FileSystem {
	t.Helper()
	vol := testVolume(t, name)
	fs, err := diskimage.OpenFileSystem(bytes.NewReader(vol), 0, int64(len(vol)))
	if err != nil {
		t.Fatal(err)
	}
	return fs
}

func TestExtAndFATVolumesListTheirFoldersInPages(t *testing.T) {
	for name, want := range map[string][]string{
		"ext4-root": {"boot", "etc"},
		"ext2-root": {"boot", "etc"},
		"esp-linux": {"EFI"},
	} {
		fs := openTestFS(t, name)
		got, more, err := fs.List("", "", 10)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var names []string
		for _, e := range got {
			names = append(names, e.Path)
		}
		names = slices.DeleteFunc(names, func(n string) bool { return n == "lost+found" })
		if !slices.Equal(names, want) || more {
			t.Errorf("%s lists %v (more %v), want %v", name, names, more, want)
		}
	}
	fs := openTestFS(t, "ext4-root")
	first, more, err := fs.List("boot", "", 2)
	if err != nil || len(first) != 2 || !more || first[0].Path != "boot/config-6.1.0-lab" {
		t.Fatalf("first page %v, more %v, %v", first, more, err)
	}
	rest, more, err := fs.List("boot", "initrd.img-6.1.0-lab", 2)
	if err != nil || len(rest) != 1 || more || rest[0].Path != "boot/vmlinuz-6.1.0-lab" || rest[0].Size != int64(len("kernel")) {
		t.Fatalf("second page %v, more %v, %v", rest, more, err)
	}
}

func TestExtAndFATVolumesWalkAndOpenTheirFiles(t *testing.T) {
	for name, file := range map[string]string{"ext4-root": "etc/fstab", "esp-linux": "EFI/debian/grubx64.efi"} {
		fs := openTestFS(t, name)
		var walked []string
		if err := fs.Walk(func(e diskimage.Entry) error { walked = append(walked, e.Path); return nil }); err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(walked, file) {
			t.Errorf("%s walked %v, want %s among them", name, walked, file)
		}
		r, size, err := fs.Open(file)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(r)
		if int64(len(b)) != size || size == 0 {
			t.Errorf("%s %s read %d of %d bytes", name, file, len(b), size)
		}
	}
}

func TestAPartitionWithoutAFileSystemOpensNone(t *testing.T) {
	if _, err := diskimage.OpenFileSystem(bytes.NewReader(make([]byte, 1<<20)), 0, 1<<20); !errors.Is(err, diskimage.ErrNoFileSystem) {
		t.Fatalf("got %v", err)
	}
}
