package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/config"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// Named repositories share the offsite_targets table, which only works because
// every off-site query filters on its role. Otherwise replication would copy
// backups into a primary location and the off-site CRUD would offer it as a
// target.
func TestNamedRepoRoleIsInvisibleToTheOffsiteQueries(t *testing.T) {
	st := newTestStore(t)

	named, err := st.UpsertOffsiteTarget(store.OffsiteTarget{
		Role: store.RoleRepo, Name: "Cold storage", Repo: "b2:bucket/cold", Enabled: true,
	})
	if err != nil {
		t.Fatalf("create named repo: %v", err)
	}
	// A real off-site target, so an empty result cannot pass for a filtered one.
	if _, err := st.UpsertOffsiteTarget(store.OffsiteTarget{
		Domain: "containers", Name: "Offsite", Repo: "b2:bucket/offsite", Enabled: true,
	}); err != nil {
		t.Fatalf("create offsite target: %v", err)
	}

	all, err := st.ListOffsiteTargets()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 1 || all[0].Name != "Offsite" {
		t.Fatalf("ListOffsiteTargets = %v, want only the replication destination", all)
	}
	forDomain, err := st.OffsiteTargetsForDomain("containers")
	if err != nil {
		t.Fatal(err)
	}
	if len(forDomain) != 1 || forDomain[0].Name != "Offsite" {
		t.Fatalf("OffsiteTargetsForDomain = %v, want only the replication destination", forDomain)
	}
	if _, found, _ := st.GetOffsiteTarget(named.ID); found {
		t.Fatal("a named repository must not be reachable through GetOffsiteTarget")
	}

	repos, err := st.ListNamedRepos()
	if err != nil {
		t.Fatal(err)
	}
	if len(repos) != 1 || repos[0].ID != named.ID {
		t.Fatalf("ListNamedRepos = %v, want only the named repository", repos)
	}
}

// An override that cannot be resolved is an error, never the domain
// repository. A fallback would look exactly like a working backup with the
// snapshot in the wrong place, and nobody would notice until a restore.
func TestItemRepoPathRefusesRatherThanFallingBack(t *testing.T) {
	dir := t.TempDir()
	st := newTestStore(t)
	svc := NewService(config.Config{
		AppKey:        strings.Repeat("a", 64),
		DataDir:       dir,
		HostMountRoot: dir,
	}, st, nil, nil, nil)

	settings, err := st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	settings.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(settings); err != nil {
		t.Fatal(err)
	}

	t.Run("no override takes the domain repository", func(t *testing.T) {
		got, err := svc.containerRepoPath(settings, store.Target{})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !strings.HasSuffix(got, "backups/containers") {
			t.Fatalf("repo = %q, want the domain repository", got)
		}
	})

	t.Run("an id that does not exist is an error, not the domain repository", func(t *testing.T) {
		_, err := svc.containerRepoPath(settings, store.Target{Repo: "ffffffffffffffffffffffffffffffff"})
		if err == nil {
			t.Fatal("a dangling override must fail loudly; falling back would look like a working backup")
		}
		if !strings.Contains(err.Error(), "no longer exists") {
			t.Fatalf("error = %v, want it to say the repository is gone", err)
		}
	})

	t.Run("a switched-off repository is an error too", func(t *testing.T) {
		off, err := st.UpsertOffsiteTarget(store.OffsiteTarget{
			Role: store.RoleRepo, Name: "Paused", Repo: "backups/paused", Enabled: false,
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.containerRepoPath(settings, store.Target{Repo: off.ID}); err == nil {
			t.Fatal("a switched-off repository must fail rather than divert the backup")
		}
	})

	t.Run("a live override resolves to its own location", func(t *testing.T) {
		on, err := st.UpsertOffsiteTarget(store.OffsiteTarget{
			Role: store.RoleRepo, Name: "Cold", Repo: "backups/cold", Enabled: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		got, err := svc.containerRepoPath(settings, store.Target{Repo: on.ID})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !strings.HasSuffix(got, "backups/cold") {
			t.Fatalf("repo = %q, want the named repository's own location", got)
		}
	})
}

// A container pointed at a named repository keeps its snapshots there. An
// overview that read only the domain repository would report it as never
// backed up.
func TestDomainReposInUseCoversEveryItemsRepository(t *testing.T) {
	dir := t.TempDir()
	st := newTestStore(t)
	svc := NewService(config.Config{
		AppKey:        strings.Repeat("a", 64),
		DataDir:       dir,
		HostMountRoot: dir,
	}, st, nil, nil, nil)

	settings, err := st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	settings.ContainersPath = "backups/containers"
	if err := st.UpdateSettings(settings); err != nil {
		t.Fatal(err)
	}

	used, err := st.UpsertOffsiteTarget(store.OffsiteTarget{
		Role: store.RoleRepo, Name: "Cold", Repo: "backups/cold", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	// Nothing points at this one, so the overview must not scan it.
	if _, err := st.UpsertOffsiteTarget(store.OffsiteTarget{
		Role: store.RoleRepo, Name: "Unused", Repo: "backups/unused", Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertTarget(store.Target{ContainerName: "plex"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.WritePlacement(store.ItemRef{Domain: "containers", Key: "plex"}, &store.HomeWrite{Repo: used.ID, Choice: store.RepoChosen}, nil, nil); err != nil {
		t.Fatal(err)
	}

	repos, skipped, err := svc.domainReposInUse(settings, "containers")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(skipped) != 0 {
		t.Fatalf("skipped = %v, want nothing skipped: both repositories are on and resolve", skipped)
	}
	if len(repos) != 2 {
		t.Fatalf("repos = %v, want the domain repository and the one in use", repos)
	}
	if !strings.HasSuffix(repos[0].Loc, "backups/containers") {
		t.Fatalf("repos[0] = %q, want the domain repository first", repos[0].Loc)
	}
	if !strings.HasSuffix(repos[1].Loc, "backups/cold") {
		t.Fatalf("repos[1] = %q, want the repository the container points at", repos[1].Loc)
	}
}

// restic retries a local location it cannot stat for many minutes before it
// gives up, so a file where a folder belongs has to be refused when it is named.
func TestANamedRepositoryAtAFileIsRefused(t *testing.T) {
	for _, loc := range []string{"notes.txt", "notes.txt/repo"} {
		f := newPlacementFixture(t)
		if err := os.WriteFile(filepath.Join(f.root, "notes.txt"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if res := f.do(http.MethodPost, "/api/repos", map[string]any{"name": "Stick", "repo": loc}); res["ok"] != false {
			t.Errorf("POST /api/repos at %s = %v, want a refusal", loc, res)
		}
	}
	f := newPlacementFixture(t)
	if res := f.do(http.MethodPost, "/api/repos", map[string]any{"name": "Stick", "repo": "new/repo"}); res["ok"] != true {
		t.Errorf("POST /api/repos at a folder still to be made = %v, want it saved", res)
	}
}
