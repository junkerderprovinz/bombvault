package store_test

import (
	"errors"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

func androidRepo(t *testing.T) *store.Repo {
	t.Helper()
	db := store.OpenMem(t)
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	return store.New(db)
}

func TestAndroidTemplatesRoundTrip(t *testing.T) {
	r := androidRepo(t)
	made, err := r.PutAndroidTemplate(store.AndroidTemplate{Name: "Photos apps", Body: `{"x":1}`})
	if err != nil || made.ID == "" {
		t.Fatalf("put: %+v %v", made, err)
	}
	made.Body = `{"x":2}`
	if _, err := r.PutAndroidTemplate(made); err != nil {
		t.Fatal(err)
	}
	all, err := r.ListAndroidTemplates()
	if err != nil || len(all) != 1 || all[0].Body != `{"x":2}` || all[0].Name != "Photos apps" {
		t.Fatalf("list: %+v %v", all, err)
	}
	if err := r.DeleteAndroidTemplate(made.ID); err != nil {
		t.Fatal(err)
	}
	if all, _ := r.ListAndroidTemplates(); len(all) != 0 {
		t.Fatalf("still there: %+v", all)
	}
}

func TestAndroidTemplateNamesAreUnique(t *testing.T) {
	r := androidRepo(t)
	if _, err := r.PutAndroidTemplate(store.AndroidTemplate{Name: "a", Body: "{}"}); err != nil {
		t.Fatal(err)
	}
	_, err := r.PutAndroidTemplate(store.AndroidTemplate{Name: "a", Body: "{}"})
	if !errors.Is(err, store.ErrAndroidTemplateName) {
		t.Fatalf("got %v, want a name clash", err)
	}
}

func TestAndroidAppBackupsKeepTheLatestPerPart(t *testing.T) {
	r := androidRepo(t)
	for _, b := range []store.AndroidAppBackup{
		{Package: "a.b", Part: "apk", SnapshotID: "s1", At: 100, Bytes: 10},
		{Package: "a.b", Part: "data", SnapshotID: "s2", At: 150, Bytes: 20},
		{Package: "a.b", Part: "data", SnapshotID: "s3", At: 200, Bytes: 25},
		{Package: "c.d", Part: "apk", SnapshotID: "s4", At: 50, Bytes: 5},
	} {
		if err := r.RecordAndroidAppBackup(b); err != nil {
			t.Fatal(err)
		}
	}
	got, err := r.AndroidAppBackups()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("want 3 rows, got %+v", got)
	}
	var data store.AndroidAppBackup
	for _, b := range got {
		if b.Package == "a.b" && b.Part == "data" {
			data = b
		}
	}
	if data.SnapshotID != "s3" || data.At != 200 || data.Bytes != 25 {
		t.Fatalf("the newer data backup must replace the older: %+v", data)
	}
}

func TestEveryBackupOfAPartIsAVersionNewestFirst(t *testing.T) {
	r := androidRepo(t)
	for _, b := range []store.AndroidAppBackup{
		{Package: "a.b", Part: "data", SnapshotID: "s1", At: 100, Bytes: 10},
		{Package: "a.b", Part: "data", SnapshotID: "s2", At: 300, Bytes: 12},
		{Package: "a.b", Part: "apk", SnapshotID: "s3", At: 200, Bytes: 5},
		{Package: "c.d", Part: "data", SnapshotID: "s4", At: 400, Bytes: 7},
	} {
		if err := r.RecordAndroidAppBackup(b); err != nil {
			t.Fatal(err)
		}
	}
	got, err := r.AndroidAppVersions("a.b")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, v := range got {
		ids = append(ids, v.SnapshotID)
	}
	if len(ids) != 3 || ids[0] != "s2" || ids[1] != "s3" || ids[2] != "s1" {
		t.Fatalf("got %v, want [s2 s3 s1]", ids)
	}
	if got[0].ID == 0 {
		t.Fatal("a version needs an id")
	}
}

func TestANoteAndTheProtectFlagStickToOneVersion(t *testing.T) {
	r := androidRepo(t)
	for _, id := range []string{"s1", "s2"} {
		if err := r.RecordAndroidAppBackup(store.AndroidAppBackup{Package: "a.b", Part: "data", SnapshotID: id, At: 100, Bytes: 1}); err != nil {
			t.Fatal(err)
		}
	}
	vs, _ := r.AndroidAppVersions("a.b")
	if err := r.UpdateAndroidAppVersion(vs[0].ID, "before the update", true); err != nil {
		t.Fatal(err)
	}
	one, err := r.AndroidAppVersion(vs[0].ID)
	if err != nil || one.Note != "before the update" || !one.Protected {
		t.Fatalf("got %+v %v", one, err)
	}
	other, _ := r.AndroidAppVersion(vs[1].ID)
	if other.Note != "" || other.Protected {
		t.Fatalf("the other version changed: %+v", other)
	}
	if _, err := r.AndroidAppVersion(9999); !errors.Is(err, store.ErrNoAndroidVersion) {
		t.Fatalf("got %v, want a missing version", err)
	}
	if err := r.UpdateAndroidAppVersion(9999, "", false); !errors.Is(err, store.ErrNoAndroidVersion) {
		t.Fatalf("got %v, want a missing version", err)
	}
}

func TestVersionsWhoseSnapshotsAreGoneAreDropped(t *testing.T) {
	r := androidRepo(t)
	for _, id := range []string{"s1", "s2", "s3"} {
		if err := r.RecordAndroidAppBackup(store.AndroidAppBackup{Package: "a.b", Part: "data", Repo: "r", SnapshotID: id, At: 100, Bytes: 1}); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.RecordAndroidAppBackup(store.AndroidAppBackup{Package: "a.b", Part: "apk", Repo: "r", SnapshotID: "s9", At: 100, Bytes: 1}); err != nil {
		t.Fatal(err)
	}
	if err := r.KeepAndroidAppVersions("a.b", "data", "r", []string{"s2"}); err != nil {
		t.Fatal(err)
	}
	got, _ := r.AndroidAppVersions("a.b")
	if len(got) != 2 {
		t.Fatalf("want the kept data version and the apk one, got %+v", got)
	}
}

func TestLabelsReplaceTheSetAndOutliveTheApp(t *testing.T) {
	r := androidRepo(t)
	if err := r.SetAndroidLabels("a.b", []string{"Banking", " work ", "Banking", ""}); err != nil {
		t.Fatal(err)
	}
	if err := r.SetAndroidLabels("c.d", []string{"work"}); err != nil {
		t.Fatal(err)
	}
	got, err := r.AndroidLabels()
	if err != nil {
		t.Fatal(err)
	}
	if len(got["a.b"]) != 2 || got["a.b"][0] != "Banking" || got["a.b"][1] != "work" || len(got["c.d"]) != 1 {
		t.Fatalf("got %v", got)
	}
	if err := r.SetAndroidLabels("a.b", nil); err != nil {
		t.Fatal(err)
	}
	got, _ = r.AndroidLabels()
	if _, ok := got["a.b"]; ok {
		t.Fatalf("a cleared app keeps no labels: %v", got)
	}
}

func TestAVersionKeepsTheAppAsItWas(t *testing.T) {
	r := androidRepo(t)
	files := int64(3)
	made := store.AndroidAppBackup{
		Package: "a.b", Part: "apk", SnapshotID: "s1", At: 100, Bytes: 10,
		Label: "Notes", VersionName: "2.1", VersionCode: 21, Files: &files, Imported: true,
	}
	if err := r.RecordAndroidAppBackup(made); err != nil {
		t.Fatal(err)
	}
	if err := r.RecordAndroidAppBackup(store.AndroidAppBackup{Package: "c.d", Part: "apk", SnapshotID: "s2", At: 90}); err != nil {
		t.Fatal(err)
	}
	all, err := r.AndroidAppVersions("")
	if err != nil || len(all) != 2 {
		t.Fatalf("every app's versions: %+v %v", all, err)
	}
	got := all[0]
	if got.Label != "Notes" || got.VersionName != "2.1" || got.VersionCode != 21 || !got.Imported || got.Files == nil || *got.Files != 3 {
		t.Fatalf("got %+v", got)
	}
	if all[1].Files != nil || all[1].Imported {
		t.Fatalf("what is not known stays unknown: %+v", all[1])
	}
}
