package diskimage

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestNormalizeJoinsTouchingAndOverlappingRanges(t *testing.T) {
	got := normalize([]Range{{Off: 20, Len: 5}, {Off: 0, Len: 10}, {Off: 10, Len: 2}, {Off: 22, Len: 10}, {Off: 40, Len: 0}})
	want := []Range{{Off: 0, Len: 12}, {Off: 20, Len: 12}}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestSubtractCutsHolesAndEnds(t *testing.T) {
	rs := []Range{{Off: 0, Len: 100}, {Off: 200, Len: 50}}
	cut := []Range{{Off: 10, Len: 10}, {Off: 90, Len: 120}, {Off: 240, Len: 100}}
	got := subtract(rs, cut)
	want := []Range{{Off: 0, Len: 10}, {Off: 20, Len: 70}, {Off: 210, Len: 30}}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestClipKeepsOnlyTheWindow(t *testing.T) {
	got := clip([]Range{{Off: 0, Len: 10}, {Off: 15, Len: 10}, {Off: 40, Len: 5}}, 5, 15)
	want := []Range{{Off: 5, Len: 5}, {Off: 15, Len: 5}}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestBitmapRunsMatchesTheBits(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // G404: a fixed seed, so a failure repeats
	for range 200 {
		count := int64(r.IntN(300) + 1)
		bm := make([]byte, (count+7)/8)
		for i := range bm {
			switch r.IntN(3) {
			case 0:
				bm[i] = 0
			case 1:
				bm[i] = 0xff
			default:
				bm[i] = byte(r.IntN(256)) //nolint:gosec // G115: IntN(256) fits a byte
			}
		}
		var want []Range
		for i := int64(0); i < count; i++ {
			if bm[i/8]&(1<<(i%8)) != 0 {
				want = append(want, Range{Off: 1000 + i, Len: 1})
			}
		}
		want = normalize(want)
		if got := bitmapRuns(bm, 1000, count); !slices.Equal(got, want) {
			t.Fatalf("count %d bitmap %x: got %v, want %v", count, bm, got, want)
		}
	}
}

func TestToBytesShiftsClustersByThePartitionStart(t *testing.T) {
	got := toBytes([]Range{{Off: 0, Len: 2}, {Off: 10, Len: 1}}, 4096, 1<<20)
	want := []Range{{Off: 1 << 20, Len: 8192}, {Off: 1<<20 + 40960, Len: 4096}}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
