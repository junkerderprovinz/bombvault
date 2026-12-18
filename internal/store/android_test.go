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
