package diskimage

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
)

// copyTries is how often a partition outside the shadow set is copied
// before the run gives up on it changing underneath.
const copyTries = 3

// errKeptChanging means a partition read from the live disk changed during
// every copy.
var errKeptChanging = errors.New("kept changing while it was copied")

// fatRegion is the length of the boot sector, reserved sectors, the FATs
// and a FAT16 root directory: what changes whenever a file on the
// partition changes. It is 0 when boot does not start a FAT file system.
func fatRegion(boot []byte) int64 {
	if len(boot) < 512 || boot[510] != 0x55 || boot[511] != 0xaa {
		return 0
	}
	if string(boot[0x52:0x57]) != "FAT32" && string(boot[0x36:0x39]) != "FAT" {
		return 0
	}
	bps := int64(le.Uint16(boot[0x0b:0x0d]))
	reserved := int64(le.Uint16(boot[0x0e:0x10]))
	fats := int64(boot[0x10])
	rootEntries := int64(le.Uint16(boot[0x11:0x13]))
	perFAT := int64(le.Uint16(boot[0x16:0x18]))
	if perFAT == 0 {
		perFAT = int64(le.Uint32(boot[0x24:0x28]))
	}
	if bps == 0 || fats == 0 || perFAT == 0 {
		return 0
	}
	return (reserved+fats*perFAT)*bps + rootEntries*32
}

// copyStable copies n bytes at off of the live disk to dst. A FAT partition
// counts as unchanged when its FAT region hashes the same before and after,
// anything else when the whole of it does; a change starts the copy over.
func copyStable(src io.ReaderAt, off, n int64, dst io.WriterAt) error {
	boot := make([]byte, 512)
	if _, err := src.ReadAt(boot, off); err != nil {
		return err
	}
	check := fatRegion(boot)
	if check == 0 || check > n {
		check = n
	}
	for range copyTries {
		before, err := hashRange(src, off, check)
		if err != nil {
			return err
		}
		if err := copyRange(src, off, n, dst); err != nil {
			return err
		}
		after, err := hashRange(src, off, check)
		if err != nil {
			return err
		}
		if before == after {
			return nil
		}
	}
	return errKeptChanging
}

func hashRange(src io.ReaderAt, off, n int64) ([32]byte, error) {
	h := sha256.New()
	if _, err := io.Copy(h, io.NewSectionReader(src, off, n)); err != nil {
		return [32]byte{}, fmt.Errorf("read the disk at %d: %w", off, err)
	}
	var sum [32]byte
	h.Sum(sum[:0])
	return sum, nil
}

func copyRange(src io.ReaderAt, off, n int64, dst io.WriterAt) error {
	buf := make([]byte, readUnit)
	for done := int64(0); done < n; {
		k := min(int64(len(buf)), n-done)
		if _, err := src.ReadAt(buf[:k], off+done); err != nil {
			return fmt.Errorf("read the disk at %d: %w", off+done, err)
		}
		if _, err := dst.WriteAt(buf[:k], done); err != nil {
			return err
		}
		done += k
	}
	return nil
}
