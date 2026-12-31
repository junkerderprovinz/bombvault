package api_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// The check runs before the retention step of the same backup, so the backup
// that first holds a broken file does not delete the last good one.
func TestABackupWithABrokenSQLiteFileKeepsTheOlderOnes(t *testing.T) {
	for _, tc := range []struct{ name, folder, tag string }{
		{"container", "appdata/nginx", "container:nginx"},
		{"file set", "docs", "fileset:docs"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rig := newFirstBackupRig(t)
			settings := mustSettings(t, rig.st)
			settings.RestoreFolder = "restore"
			if err := rig.st.UpdateSettings(settings); err != nil {
				t.Fatal(err)
			}
			backUp := func() error {
				_, err := rig.svc.Backup(context.Background(), "nginx")
				return err
			}
			if tc.folder == "docs" {
				set, err := rig.st.CreateFileSet(store.FileSet{Name: "docs", Path: "docs", Enabled: true})
				if err != nil {
					t.Fatal(err)
				}
				backUp = func() error {
					_, err := rig.svc.BackupFileSet(context.Background(), set.ID)
					return err
				}
			}
			broken := []byte("SQLite format 3\x00" + strings.Repeat("\x00", 8192))
			file := rig.root + "/" + tc.folder + "/app.db"
			if err := os.WriteFile(file, broken, 0o600); err != nil {
				t.Fatal(err)
			}
			rig.eng.dumpRawData = broken
			rig.eng.noLockEntries = []restic.FileEntry{{Path: file, Type: "file", Size: int64(len(broken))}}

			if err := backUp(); err != nil {
				t.Fatal(err)
			}
			if !forgotSince(rig.eng, 0, tc.tag) {
				t.Fatal("the backup that only found the file did not apply retention")
			}
			mark := len(rig.eng.forgetTags)
			if err := backUp(); err != nil {
				t.Fatal(err)
			}
			if forgotSince(rig.eng, mark, tc.tag) {
				t.Error("old backups were deleted although the newest one holds a broken database")
			}
			if rows := heldRows(t, rig.svc); len(rows) != 1 || rows[0].Metric != "sqlite_damaged" {
				t.Errorf("held findings = %+v, want the damaged file", rows)
			}
		})
	}
}
