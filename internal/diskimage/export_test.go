package diskimage

import "io"

// SetMinSegmentForTest lowers the smallest segment size so test images stay
// small, and returns a function that restores it.
func SetMinSegmentForTest(n int64) func() {
	prev := segmentFor
	segmentFor = func(size int64) int64 {
		seg := n
		for size > seg*maxSegments {
			seg *= 2
		}
		return seg
	}
	return func() { segmentFor = prev }
}

// FATHas reports whether the FAT volume in the size bytes at off of r holds
// a file or folder at p.
func FATHas(r io.ReaderAt, off, size int64, p string) (bool, error) {
	v, err := openFAT(r, off, size)
	if err != nil {
		return false, err
	}
	return v.exists(p)
}
