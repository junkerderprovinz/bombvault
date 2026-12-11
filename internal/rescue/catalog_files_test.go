package rescue

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/diskimage/linuxdisk"
	"github.com/junkerderprovinz/bombvault/internal/restic"
)

func filesRecord(t *testing.T, snaps ...linuxdisk.FileSnapshot) map[string][]byte {
	t.Helper()
	b, err := json.Marshal(snaps)
	if err != nil {
		t.Fatal(err)
	}
	return map[string][]byte{linuxdisk.RecordFiles: b, linuxdisk.RecordStack: []byte("{}")}
}

func TestTheFileSetsOfAnImageAreFoundInACopyOfItsRepository(t *testing.T) {
	recs := filesRecord(t, linuxdisk.FileSnapshot{ID: "aa11", Path: "/"}, linuxdisk.FileSnapshot{ID: "bb22", Path: "/home"})
	copied := []restic.Snapshot{{ID: "cc33", Original: "aa11"}, {ID: "bb22"}}
	if err := fileSetsHere(recs, copied); err != nil {
		t.Fatal(err)
	}
	var got []linuxdisk.FileSnapshot
	if err := json.Unmarshal(recs[linuxdisk.RecordFiles], &got); err != nil {
		t.Fatal(err)
	}
	if got[0].ID != "cc33" || got[0].Path != "/" || got[1].ID != "bb22" {
		t.Errorf("file sets %+v, want the copy's ID for the first and the second as it was", got)
	}
}

func TestAnImageWhoseFileSetsAreMissingIsRefused(t *testing.T) {
	recs := filesRecord(t, linuxdisk.FileSnapshot{ID: "aa11", Path: "/"})
	err := fileSetsHere(recs, []restic.Snapshot{{ID: "cc33", Original: "ffff"}})
	if err == nil || !strings.Contains(err.Error(), "/") {
		t.Fatalf("err = %v", err)
	}
	if err := fileSetsHere(map[string][]byte{linuxdisk.RecordStack: []byte("{}")}, nil); err != nil {
		t.Errorf("an image without file sets: %v", err)
	}
}
