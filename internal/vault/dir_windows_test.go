package vault

import (
	"path/filepath"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestPrepareLetsOnlySystemAndAdministratorsIn(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Vault")
	if err := Prepare(dir); err != nil {
		t.Fatal(err)
	}
	sd, err := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	control, _, err := sd.Control()
	if err != nil || control&windows.SE_DACL_PROTECTED == 0 {
		t.Fatalf("the folder still takes its access from above: control %x, %v", control, err)
	}
	dacl, _, err := sd.DACL()
	if err != nil || dacl == nil {
		t.Fatalf("no access list: %v", err)
	}
	want := map[string]bool{"S-1-5-18": true, "S-1-5-32-544": true}
	if int(dacl.AceCount) != len(want) {
		t.Fatalf("%d entries, want %d", dacl.AceCount, len(want))
	}
	for i := range uint32(dacl.AceCount) {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil {
			t.Fatal(err)
		}
		sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart)).String() //nolint:gosec // G103: the SID starts at SidStart
		if !want[sid] {
			t.Errorf("%s may open the folder", sid)
		}
	}
}
