package diskimage

import (
	"io"
	"time"
)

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

// SetRemoteForTest sets how much one remote read carries and how long an
// idle remote session lives, and returns a function that restores both.
func SetRemoteForTest(read int, idle time.Duration) func() {
	prevRead, prevIdle := maxRemoteRead, remoteIdle
	maxRemoteRead, remoteIdle = read, idle
	return func() { maxRemoteRead, remoteIdle = prevRead, prevIdle }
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

// GUIDBytesForTest is the on-disk form of the GUID s.
func GUIDBytesForTest(s string) ([]byte, error) { return guidBytes(s) }

// SetCloneChunkForTest lowers how much of a used range a clone copies at
// once, so a test disk takes several steps, and returns a function that
// restores it.
func SetCloneChunkForTest(n int) func() {
	prev := cloneChunk
	cloneChunk = n
	return func() { cloneChunk = prev }
}
