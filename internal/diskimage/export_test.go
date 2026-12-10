package diskimage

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
