package linuxdisk

import (
	"strings"
	"testing"
)

func TestParseDomainKeepsTheFinishedRanges(t *testing.T) {
	in := `# Domain logfile created by partclone.xfs v0.3.36
# Source: x.img
# Offset: 0x00000000
# current_pos  current_status
0x12C00000     ?
#      pos        size  status
0x00000000  0x00007000  +
0x00007000  0x00009000  ?
0x00010000  0x00708000  +
0x00718000  0x043E8000  ?
`
	got, err := ParseDomain(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	want := []Range{{Off: 0, Len: 0x7000}, {Off: 0x10000, Len: 0x708000}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestParseDomainJoinsTouchingRanges(t *testing.T) {
	in := "0x0 ?\n0x0 0x1000 +\n0x1000 0x1000 +\n0x3000 0x10 +\n"
	got, err := ParseDomain(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != (Range{Off: 0, Len: 0x2000}) || got[1] != (Range{Off: 0x3000, Len: 0x10}) {
		t.Fatalf("got %+v", got)
	}
}

func TestParseDomainRefusesABrokenLine(t *testing.T) {
	if _, err := ParseDomain(strings.NewReader("0x0 ?\n0x0 zz +\n")); err == nil {
		t.Fatal("a broken line passed")
	}
}

func TestParseDomainReadsEveryFixture(t *testing.T) {
	for _, name := range []string{"xfs.domain", "btrfs.domain", "ext4a.domain"} {
		if rs := loadDomain(t, name); len(rs) == 0 || rs[0].Off != 0 {
			t.Fatalf("%s: %+v", name, rs)
		}
	}
}
