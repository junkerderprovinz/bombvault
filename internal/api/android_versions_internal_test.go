package api

import (
	"context"
	"slices"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/androidapps"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

type keepEngine struct {
	ResticEngine
	policy restic.RetentionPolicy
	tags   []string
	snaps  []restic.Snapshot
	after  []restic.Snapshot
	tagged [][]string
}

func (e *keepEngine) ForgetPolicy(_ context.Context, _ string, p restic.RetentionPolicy, _ restic.Mode, tags []string, _ bool) (int, error) {
	e.policy, e.tags = p, tags
	return 1, nil
}

func (e *keepEngine) Snapshots(context.Context, string, restic.Mode) ([]restic.Snapshot, error) {
	return e.snaps, nil
}

func (e *keepEngine) Tag(_ context.Context, _ string, ids, add, remove []string, _ restic.Mode) error {
	e.tagged = append(e.tagged, slices.Concat(ids, []string{"+"}, add, []string{"-"}, remove))
	if e.after != nil {
		e.snaps = e.after
	}
	return nil
}

func memRepo(t *testing.T) *store.Repo {
	t.Helper()
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	return store.New(db)
}

func TestKeepingAppBackupsSparesProtectedOnesAndDropsTheForgottenVersions(t *testing.T) {
	st := memRepo(t)
	for _, id := range []string{"s1", "s2", "s3"} {
		if err := st.RecordAndroidAppBackup(store.AndroidAppBackup{Package: "a.b", Part: "data", Repo: "r1", SnapshotID: id, At: 100, Bytes: 1}); err != nil {
			t.Fatal(err)
		}
	}
	tag := androidapps.Tags("a.b", androidapps.PartData)[1]
	eng := &keepEngine{snaps: []restic.Snapshot{{ID: "s2xxxx", Tags: []string{tag}}, {ID: "s3xxxx", Tags: []string{tag}}, {ID: "s1other", Tags: []string{"app:other"}}}}
	s := &Service{engine: eng, store: st}
	s.keepAndroidBackups(context.Background(), &resticAppRepo{engine: eng, repo: "/r"}, "r1", "a.b", androidapps.PartData, 2)
	if !eng.policy.KeepProtected || eng.policy.KeepLast != 2 || !slices.Equal(eng.tags, []string{tag}) {
		t.Fatalf("policy %+v tags %v", eng.policy, eng.tags)
	}
	got, _ := st.AndroidAppVersions("a.b")
	if len(got) != 2 {
		t.Fatalf("the forgotten version must go from the list: %+v", got)
	}
}

func TestProtectingASnapshotTagsItAndFindsItUnderItsNewId(t *testing.T) {
	eng := &keepEngine{snaps: []restic.Snapshot{{ID: "new1", Original: "old1", Tags: []string{restic.ProtectedTag}}}}
	r := &resticAppRepo{engine: eng, repo: "/r"}
	after, err := r.SetProtected(context.Background(), []string{"old1"}, true)
	if err != nil || after["old1"] != "new1" {
		t.Fatalf("got %v %v", after, err)
	}
	if len(eng.tagged) != 1 || !slices.Contains(eng.tagged[0], restic.ProtectedTag) {
		t.Fatalf("tagged %v", eng.tagged)
	}
}

func TestUnprotectingASnapshotFindsItAfterItsSecondTagChange(t *testing.T) {
	eng := &keepEngine{
		snaps: []restic.Snapshot{{ID: "mid1", Original: "old1", Tags: []string{restic.ProtectedTag}}},
		after: []restic.Snapshot{{ID: "new2", Original: "old1"}},
	}
	r := &resticAppRepo{engine: eng, repo: "/r"}
	after, err := r.SetProtected(context.Background(), []string{"mid1"}, false)
	if err != nil || after["mid1"] != "new2" {
		t.Fatalf("got %v %v", after, err)
	}
}
