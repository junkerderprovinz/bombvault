package rescue

import (
	"slices"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/diskimage"
)

func TestTheUsedBlocksOfAPartitionComeFromItsDomainFile(t *testing.T) {
	const domain = `# Domain logfile created by partclone
# current_pos  current_status
0x00000000     +
#      pos        size  status
0x00000000  0x00001000  +
0x00001000  0x00003000  ?
0x00004000  0x00002000  +
0x00006000  0x0000a000  ?
`
	got, err := parseDomain(domain, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	want := []diskimage.Range{{Off: 1 << 20, Len: 0x1000}, {Off: 1<<20 + 0x4000, Len: 0x2000}}
	if !slices.Equal(got, want) {
		t.Errorf("ranges %v, want %v", got, want)
	}
	if _, err := parseDomain("0x0 zz +\n", 0); err == nil {
		t.Error("a broken line was read")
	}
}
