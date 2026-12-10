package diskimage

import "time"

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
