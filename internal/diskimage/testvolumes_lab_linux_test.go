//go:build imagelab

package diskimage_test

import (
	"compress/gzip"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// The image check reads real file systems, so its test volumes come from the
// real tools. This test makes them in the lab and leaves them in
// BV_TESTDATA_OUT, from where they go into testdata.

const (
	labRootUUID = "6a1c3d55-0f39-4f9e-9a2b-5b0d6e7c8f10"
	labSwapUUID = "0b7e2f4a-93c1-4d8e-a5f6-1c2d3e4f5a6b"
	labESPID    = "1234ABCD"
)

func TestLabMakesTheCheckVolumes(t *testing.T) {
	labOnly(t)
	out := os.Getenv("BV_TESTDATA_OUT")
	if out == "" {
		t.Skip("BV_TESTDATA_OUT names no folder")
	}
	dir := t.TempDir()

	fstab := fmt.Sprintf("# /etc/fstab\nUUID=%s / ext4 errors=remount-ro 0 1\nUUID=%s-%s /boot/efi vfat umask=0077 0 1\nUUID=%s none swap sw 0 0\ntmpfs /tmp tmpfs defaults 0 0\n",
		labRootUUID, labESPID[:4], labESPID[4:], labSwapUUID)
	for name, files := range map[string]map[string]string{
		"ext4-root":     {"etc/fstab": fstab, "boot/vmlinuz-6.1.0-lab": "kernel", "boot/initrd.img-6.1.0-lab": "initramfs", "boot/config-6.1.0-lab": "config"},
		"ext4-noinitrd": {"etc/fstab": fstab, "boot/vmlinuz-6.1.0-lab": "kernel"},
	} {
		tree := filepath.Join(dir, name)
		for p, body := range files {
			writeLabFile(t, filepath.Join(tree, p), []byte(body))
		}
		sh(t, fmt.Sprintf("ln -s boot/vmlinuz-6.1.0-lab %s/vmlinuz", tree))
		img := filepath.Join(dir, name+".img")
		sh(t, fmt.Sprintf("truncate -s 8M %s && mkfs.ext4 -q -F -U %s -L root -d %s %s", img, labRootUUID, tree, img))
		gzipInto(t, img, filepath.Join(out, name+".img.gz"))
	}
	// ext2 maps blocks without extents, which the reader walks another way.
	tree, img := filepath.Join(dir, "ext4-root"), filepath.Join(dir, "ext2-root.img")
	sh(t, fmt.Sprintf("truncate -s 8M %s && mkfs.ext2 -q -F -U %s -d %s %s", img, labRootUUID, tree, img))
	gzipInto(t, img, filepath.Join(out, "ext2-root.img.gz"))

	for name, files := range map[string][]string{
		"esp-linux": {"EFI/debian/grubx64.efi", "EFI/debian/shimx64.efi"},
	} {
		tree, img := filepath.Join(dir, name), filepath.Join(dir, name+".img")
		for _, f := range files {
			writeLabFile(t, filepath.Join(tree, f), []byte("efi"))
		}
		sh(t, fmt.Sprintf("truncate -s 4M %s && mkfs.vfat -i %s %s && mcopy -s -i %s %s/EFI ::/", img, labESPID, img, img, tree))
		gzipInto(t, img, filepath.Join(out, name+".img.gz"))
	}

	swap := filepath.Join(dir, "swap.img")
	sh(t, fmt.Sprintf("truncate -s 1M %s && mkswap -q -U %s %s", swap, labSwapUUID, swap))
	gzipInto(t, swap, filepath.Join(out, "swap.img.gz"))

	for name, hive := range map[string][]byte{"ntfs-windows": labHive(true), "ntfs-badhive": labHive(false)} {
		img, mnt := filepath.Join(dir, name+".img"), filepath.Join(dir, name+".mnt")
		writeLabFile(t, filepath.Join(dir, name+".hive"), hive)
		sh(t, fmt.Sprintf("truncate -s 8M %s && mkntfs -Q -q -F %s && mkdir %s && mount -t ntfs-3g %s %s && mkdir -p %s/Windows/System32/config && cp %s %s/Windows/System32/config/SYSTEM && umount %s",
			img, img, mnt, img, mnt, mnt, filepath.Join(dir, name+".hive"), mnt, mnt))
		gzipInto(t, img, filepath.Join(out, name+".img.gz"))
	}
}

// labHive is the first page of a registry hive: the regf base block with its
// checksum over the first 508 bytes, right or broken.
func labHive(valid bool) []byte {
	b := make([]byte, 8192)
	copy(b, "regf")
	binary.LittleEndian.PutUint32(b[4:], 7)
	binary.LittleEndian.PutUint32(b[8:], 7)
	binary.LittleEndian.PutUint32(b[20:], 1)
	binary.LittleEndian.PutUint32(b[24:], 6)
	binary.LittleEndian.PutUint32(b[40:], 4096)
	var sum uint32
	for i := 0; i < 508; i += 4 {
		sum ^= binary.LittleEndian.Uint32(b[i:])
	}
	if !valid {
		sum++
	}
	binary.LittleEndian.PutUint32(b[508:], sum)
	copy(b[4096:], "hbin")
	return b
}

func writeLabFile(t *testing.T, p string, b []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func gzipInto(t *testing.T, src, dst string) {
	t.Helper()
	b, err := os.ReadFile(src) //nolint:gosec // G304: a volume the test made
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(dst) //nolint:gosec // G304: the folder the lab names
	if err != nil {
		t.Fatal(err)
	}
	zw, _ := gzip.NewWriterLevel(f, gzip.BestCompression)
	if _, err := zw.Write(b); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}
