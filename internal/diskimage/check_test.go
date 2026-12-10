package diskimage_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
	"github.com/junkerderprovinz/bombvault/internal/diskimage/diskimagetest"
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

// windowsDisk is a GPT disk with an ESP and an NTFS volume, the ESP holding
// the boot store when bcd is set.
func windowsDisk(t *testing.T, bcd bool) diskimage.ImageFile {
	t.Helper()
	esp, vol := windowsESP(bcd), ntfsVolume(t)
	img := make([]byte, 20<<20)
	espFirst, volFirst := int64(2048), int64(2048+len(esp)/512)
	diskimagetest.WriteGPT(img, []diskimagetest.Part{
		{First: espFirst, Last: volFirst - 1, Type: diskimagetest.TypeESP, Name: "EFI system partition"},
		{First: volFirst, Last: volFirst + int64(len(vol))/512 - 1, Type: diskimagetest.TypeBasicData, Name: "Basic data partition"},
	})
	copy(img[espFirst*512:], esp)
	copy(img[volFirst*512:], vol)
	path := filepath.Join(t.TempDir(), "win.img")
	if err := os.WriteFile(path, img, 0o600); err != nil {
		t.Fatal(err)
	}
	return diskimage.ImageFile{Path: path, Identity: diskimage.Identity{Serial: "WIN1", Sector: 512}}
}

func TestCheckFindsTheBootFilesOfAWindowsDisk(t *testing.T) {
	repo := newRepoRun(t, windowsDisk(t, true))
	id, _ := repo.Latest()
	res, err := diskimage.Check(context.Background(), repo, id, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 1 || !res[0].Boot {
		t.Errorf("result %+v, want the boot files checked", res)
	}
}

func TestCheckRefusesAWindowsDiskWhoseESPLacksTheBootStore(t *testing.T) {
	repo := newRepoRun(t, windowsDisk(t, false))
	id, _ := repo.Latest()
	if _, err := diskimage.Check(context.Background(), repo, id, 2); err == nil || !strings.Contains(err.Error(), "BCD") {
		t.Fatalf("got %v, want the missing boot store named", err)
	}
}
