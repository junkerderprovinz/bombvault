// Package linuxdisk reads Linux disks for whole-disk images: the stack of
// partitions, LVM, LUKS and file systems on them, the ranges that hold data,
// and the steps that build the stack again on a new disk.
package linuxdisk

import (
	"slices"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

// Range is a byte range, relative to whatever the function names.
type Range = diskimage.Range

// merge sorts rs and joins ranges that overlap or touch. Empty ranges go.
func merge(rs []Range) []Range {
	out := make([]Range, 0, len(rs))
	for _, r := range rs {
		if r.Len > 0 {
			out = append(out, r)
		}
	}
	slices.SortFunc(out, func(a, b Range) int {
		switch {
		case a.Off < b.Off:
			return -1
		case a.Off > b.Off:
			return 1
		}
		return 0
	})
	n := 0
	for _, r := range out {
		if n > 0 && r.Off <= out[n-1].Off+out[n-1].Len {
			if end := r.Off + r.Len; end > out[n-1].Off+out[n-1].Len {
				out[n-1].Len = end - out[n-1].Off
			}
			continue
		}
		out[n] = r
		n++
	}
	return out[:n]
}

// shift moves every range by off and keeps only what lies inside [0, limit)
// after the move, so ranges of a partition become ranges of its disk.
func shift(rs []Range, off, limit int64) []Range {
	out := make([]Range, 0, len(rs))
	for _, r := range rs {
		start, end := r.Off+off, r.Off+r.Len+off
		start = max(start, off)
		end = min(end, off+limit)
		if end > start {
			out = append(out, Range{Off: start, Len: end - start})
		}
	}
	return out
}

// clip keeps the parts of rs inside [0, size).
func clip(rs []Range, size int64) []Range {
	return shift(rs, 0, size)
}
