package api

import (
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

func TestOwnReposNamesEveryRepositoryTheRunsWriteToOnce(t *testing.T) {
	f := newPlacementFixture(t)
	settings, err := f.st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	files, err := f.svc.resolveRepo(settings.FilesPath)
	if err != nil {
		t.Fatal(err)
	}
	f.target("files", "Box", "s3:box/files")
	f.target("containers", "Box again", "s3:box/files")
	if _, err := f.st.CreateOffsiteTarget(store.OffsiteTarget{Domain: "files", Name: "Off", Repo: "s3:box/off"}); err != nil {
		t.Fatal(err)
	}

	repos, err := f.svc.OwnRepos()
	if err != nil {
		t.Fatal(err)
	}
	count := map[string]int{}
	var locs []string
	for _, r := range repos {
		count[r.Repo]++
		locs = append(locs, r.Repo)
	}
	if count[files] != 1 || count["s3:box/files"] != 1 {
		t.Errorf("repos = %v, want the folder section's own and the copy's once each", locs)
	}
	if count["s3:box/off"] != 0 {
		t.Errorf("repos = %v, want the switched-off copy left out", locs)
	}
}

func TestOwnReposSaysWhichRepositoryIsShared(t *testing.T) {
	f := newPlacementFixture(t)
	settings, err := f.st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	files, err := f.svc.resolveRepo(settings.FilesPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.st.PutSharedRepo(store.SharedRepo{Repo: files, Owner: "nas-id"}); err != nil {
		t.Fatal(err)
	}

	repos, err := f.svc.OwnRepos()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range repos {
		if r.Repo == files {
			if r.Mode.Sharing != restic.SharingMember {
				t.Fatalf("sharing = %v, want a member's", r.Mode.Sharing)
			}
			return
		}
	}
	t.Fatal("the shared repository is not listed")
}
