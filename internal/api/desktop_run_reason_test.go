package api_test

import (
	"context"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/platform"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

func TestADesktopRunSaysTheSetFolderIsNotOnThisComputer(t *testing.T) {
	for _, desktop := range []bool{false, true} {
		rig := newFirstBackupRig(t)
		if desktop {
			rig.svc.SetPlatform(platform.Desktop{})
		}
		set, err := rig.st.CreateFileSet(store.FileSet{Name: "gone", Path: "gone", Enabled: true})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := rig.svc.BackupFileSet(context.Background(), set.ID); err == nil {
			t.Fatal("a backup of a folder that is gone succeeded")
		}
		runs, err := rig.st.ListRuns(5)
		if err != nil || len(runs) != 1 {
			t.Fatalf("runs = %+v, %v", runs, err)
		}
		if got := runs[0].Error == store.ReasonSetFolderGoneDesktop; got != desktop {
			t.Errorf("desktop=%v: run error %q", desktop, runs[0].Error)
		}
	}
}
