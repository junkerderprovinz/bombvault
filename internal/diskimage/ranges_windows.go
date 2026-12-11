package diskimage

import (
	"cmp"
	"slices"
)

// normalize sorts ranges and joins the ones that touch or overlap.
func normalize(rs []Range) []Range {
	rs = slices.DeleteFunc(slices.Clone(rs), func(r Range) bool { return r.Len <= 0 })
	slices.SortFunc(rs, func(a, b Range) int { return cmp.Compare(a.Off, b.Off) })
	var out []Range
	for _, r := range rs {
		if n := len(out); n > 0 && r.Off <= out[n-1].Off+out[n-1].Len {
			out[n-1].Len = max(out[n-1].Len, r.Off+r.Len-out[n-1].Off)
			continue
		}
		out = append(out, r)
	}
	return out
}

// subtract removes cut from rs. Both have to be normalized.
func subtract(rs, cut []Range) []Range {
	var out []Range
	j := 0
	for _, r := range rs {
		start, end := r.Off, r.Off+r.Len
		for j < len(cut) && cut[j].Off+cut[j].Len <= start {
			j++
		}
		for k := j; k < len(cut) && cut[k].Off < end; k++ {
			if cut[k].Off > start {
				out = append(out, Range{Off: start, Len: cut[k].Off - start})
			}
			start = max(start, cut[k].Off+cut[k].Len)
		}
		if start < end {
			out = append(out, Range{Off: start, Len: end - start})
		}
	}
	return out
}

// clip keeps the parts of rs inside [off, off+n).
func clip(rs []Range, off, n int64) []Range {
	var out []Range
	for _, r := range rs {
		s, e := max(r.Off, off), min(r.Off+r.Len, off+n)
		if s < e {
			out = append(out, Range{Off: s, Len: e - s})
		}
	}
	return out
}

// bitmapRuns turns a cluster bitmap that starts at cluster first into runs of
// set clusters. Bits past count are ignored.
func bitmapRuns(bitmap []byte, first, count int64) []Range {
	var out []Range
	run := int64(-1)
	for i := int64(0); i < count; i++ {
		set := bitmap[i/8]&(1<<(i%8)) != 0
		switch {
		case set && run < 0:
			run = i
		case !set && run >= 0:
			out = append(out, Range{Off: first + run, Len: i - run})
			run = -1
		}
		// Whole bytes of free or used clusters are the common case.
		if i%8 == 0 && (!set && bitmap[i/8] == 0 || set && bitmap[i/8] == 0xff && i+8 <= count) {
			i += 7
		}
	}
	if run >= 0 {
		out = append(out, Range{Off: first + run, Len: count - run})
	}
	return out
}

// toBytes turns cluster ranges into byte ranges of the disk for a volume
// that starts at base.
func toBytes(clusters []Range, cluster, base int64) []Range {
	out := make([]Range, len(clusters))
	for i, r := range clusters {
		out[i] = Range{Off: base + r.Off*cluster, Len: r.Len * cluster}
	}
	return out
}
