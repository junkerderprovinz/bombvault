package diskimage

import (
	"errors"
	"testing"
)

func TestTheRoomNeededGrowsWithTheVolumeWithinBounds(t *testing.T) {
	for _, c := range []struct{ size, want int64 }{
		{900 << 20, 320 << 20},
		{5 << 30, 512 << 20},
		{500 << 30, 1 << 30},
	} {
		if got := roomNeeded(c.size); got != c.want {
			t.Errorf("size %d: got %d, want %d", c.size, got, c.want)
		}
	}
}

func TestChangeRoomTakesTheStoreAndItsCap(t *testing.T) {
	free := map[string]int64{"C": 50 << 30, "D": 200 << 30}
	lookup := func(v string) (int64, error) {
		f, ok := free[v]
		if !ok {
			return 0, errors.New("no such volume")
		}
		return f, nil
	}
	if r, _ := changeRoom(nil, lookup, "C"); r != 50<<30 {
		t.Fatalf("no association: %d", r)
	}
	capped := []diffArea{{Volume: "C", Store: "D", Max: 2 << 30, Allocate: 1 << 30, Used: 1536 << 20}}
	if r, _ := changeRoom(capped, lookup, "C"); r != 512<<20 {
		t.Fatalf("capped: %d", r)
	}
	open := []diffArea{{Volume: "C", Store: "D", Max: -1, Allocate: 1 << 30, Used: 256 << 20}}
	if r, _ := changeRoom(open, lookup, "C"); r != 200<<30+768<<20 {
		t.Fatalf("unbounded: %d", r)
	}
}
