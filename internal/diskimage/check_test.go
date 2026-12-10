package diskimage_test

import (
	"context"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

func TestCheckReadsBackASampleOfSegments(t *testing.T) {
	r := newRun(t, 4<<20)
	r.backup()
	id, _ := r.repo.Latest()
	res, err := diskimage.Check(context.Background(), r.repo, id, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 1 || res[0].Checked != 5 || res[0].Key != "SNA" {
		t.Fatalf("result %+v", res)
	}
}

func TestCheckFindsASegmentThatDoesNotMatchItsHash(t *testing.T) {
	r := newRun(t, 2<<20)
	r.backup()
	id, snap := r.repo.Latest()
	for name, f := range snap.Files {
		if strings.HasPrefix(name, "SNA/seg/") && len(f.Data) > 0 {
			f.Data[0] ^= 0xFF
		}
	}
	if _, err := diskimage.Check(context.Background(), r.repo, id, 1000); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("got %v, want the damaged segment found", err)
	}
}
