package api

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

// repoFile puts a file where nas keeps its shared repository and returns its
// path, for a test to look whether it is still there.
func repoFile(t *testing.T, nas *instance) string {
	t.Helper()
	dir := filepath.Join(nas.svc.cfg.HostMountRoot, "shared", sharedRepoFolder)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "config")
	if err := os.WriteFile(file, []byte("repository"), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

func giveUp(t *testing.T, nas *instance) (untold []string) {
	t.Helper()
	untold, err := nas.svc.GiveUpSharedRepo(context.Background())
	if err != nil {
		t.Fatalf("give up: %v", err)
	}
	return untold
}

// goesAway takes in out of the group's relay, as shutting it down does, and
// returns what brings it back.
func goesAway(t *testing.T, in, seenBy *instance) (comeBack func()) {
	t.Helper()
	in.svc.StopGroup()
	waitLong(t, "the instance to be away", func() bool { _, ok := seenBy.svc.reachableMember(in.id(t)); return !ok })
	return func() {
		t.Helper()
		in.svc.applyGroup()
		waitLong(t, "the two to see each other again", func() bool {
			_, there := seenBy.svc.reachableMember(in.id(t))
			_, back := in.svc.reachableMember(seenBy.id(t))
			return there && back
		})
	}
}

func TestGivingUpASharedRepositoryStopsItsServerAndLeavesTheBackups(t *testing.T) {
	nas, tower, ring := sharedPair(t)
	v := setUpShared(t, nas)
	joined(t, nas, tower)
	if _, err := nas.svc.CopyIntoOwnSharedRepo(context.Background()); err != nil {
		t.Fatal(err)
	}
	file, keys := repoFile(t, nas), ring.hosts()

	if untold := giveUp(t, nas); len(untold) != 0 {
		t.Errorf("%v did not hear, want everybody told", untold)
	}

	dock := nas.svc.docker.(*receiverDocker)
	if !slices.Equal(dock.stopped, []string{sharedServerName}) || !slices.Equal(dock.removed, []string{sharedServerName}) {
		t.Errorf("stopped %v and removed %v, want %s", dock.stopped, dock.removed, sharedServerName)
	}
	if _, err := nas.svc.sharedServerView(context.Background()); !errors.Is(err, errNoSharedRepo) {
		t.Errorf("the card answers %v, want %v", err, errNoSharedRepo)
	}
	if got := targetsAt(t, nas, v.Repo); len(got) != 0 {
		t.Errorf("%d copy targets still point at it", len(got))
	}
	if got := htpasswdUsers(t, nas); len(got) != 0 {
		t.Errorf("logins %v still work", got)
	}
	if raw, err := os.ReadFile(file); err != nil || string(raw) != "repository" { //nolint:gosec // a test's own folder
		t.Errorf("the repository's file reads %q, %v", raw, err)
	}
	if got := ring.hosts(); !slices.Equal(got, keys) {
		t.Errorf("keys %v, want the repository untouched with %v", got, keys)
	}
}

func TestMembersHearThatASharedRepositoryIsGivenUp(t *testing.T) {
	nas, tower, _ := sharedPair(t)
	setUpShared(t, nas)
	joined(t, nas, tower)
	repo := joinOf(t, tower, store.SharedJoinOut, nas).Repo
	for _, tg := range targetsAt(t, tower, repo) {
		tg.Enabled = true
		if _, err := tower.st.UpsertOffsiteTarget(tg); err != nil {
			t.Fatal(err)
		}
	}

	giveUp(t, nas)

	if got := joinOf(t, tower, store.SharedJoinOut, nas).State; got != store.SharedJoinRemoved {
		t.Errorf("tower's join is %s, want %s", got, store.SharedJoinRemoved)
	}
	for _, tg := range targetsAt(t, tower, repo) {
		if tg.Enabled {
			t.Errorf("tower still copies its %s there", tg.Domain)
		}
	}
	if left, err := nas.st.ListSharedJoins(store.SharedJoinIn); err != nil || len(left) != 0 {
		t.Errorf("nas keeps %+v, %v; want nothing left to tell", left, err)
	}
}

func TestAServerStillWaitingForAnAnswerIsTurnedDownWhenTheRepositoryIsGivenUp(t *testing.T) {
	nas, tower, _ := sharedPair(t)
	setUpShared(t, nas)
	if _, err := tower.svc.JoinSharedRepo(context.Background(), nas.id(t)); err != nil {
		t.Fatal(err)
	}
	giveUp(t, nas)
	if got := joinOf(t, tower, store.SharedJoinOut, nas).State; got != store.SharedJoinRefused {
		t.Errorf("tower's join is %s, want %s", got, store.SharedJoinRefused)
	}
}

func TestAMemberThatIsAwayHearsLaterThatTheRepositoryIsGivenUp(t *testing.T) {
	nas, tower, _ := sharedPair(t)
	setUpShared(t, nas)
	joined(t, nas, tower)
	comeBack := goesAway(t, tower, nas)

	if untold := giveUp(t, nas); !slices.Equal(untold, []string{"tower"}) {
		t.Fatalf("%v did not hear, want tower", untold)
	}

	comeBack()
	if untold := nas.svc.tellGivenUp(context.Background()); len(untold) != 0 {
		t.Errorf("%v did not hear after coming back", untold)
	}
	if got := joinOf(t, tower, store.SharedJoinOut, nas).State; got != store.SharedJoinRemoved {
		t.Errorf("tower's join is %s, want %s", got, store.SharedJoinRemoved)
	}
}

func TestASharedRepositoryIsNotGivenUpWhileACopyRunsThere(t *testing.T) {
	for name, tc := range map[string]struct {
		names string
		at    func(nas, tower *instance) (*instance, string)
	}{
		"of this server": {"nas", func(nas, _ *instance) (*instance, string) { return nas, "shared/shared" }},
		"of a member": {"tower", func(nas, tower *instance) (*instance, string) {
			return tower, joinOf(t, tower, store.SharedJoinOut, nas).Repo
		}},
	} {
		t.Run(name, func(t *testing.T) {
			nas, tower, _ := sharedPair(t)
			setUpShared(t, nas)
			joined(t, nas, tower)
			if _, err := nas.svc.CopyIntoOwnSharedRepo(context.Background()); err != nil {
				t.Fatal(err)
			}
			in, repo := tc.at(nas, tower)
			release, ok := in.svc.beginSharedCopy(repo)
			if !ok {
				t.Fatal("the copy did not start")
			}

			if _, err := nas.svc.GiveUpSharedRepo(context.Background()); err == nil || !strings.Contains(err.Error(), tc.names) {
				t.Fatalf("err = %v, want a refusal that names %s", err, tc.names)
			}
			if _, err := nas.svc.sharedServerView(context.Background()); err != nil {
				t.Fatalf("the repository is gone all the same: %v", err)
			}
			for _, other := range []struct {
				in   *instance
				repo string
			}{{nas, "shared/shared"}, {tower, joinOf(t, tower, store.SharedJoinOut, nas).Repo}} {
				again, ok := other.in.svc.beginSharedCopy(other.repo)
				if !ok {
					t.Fatalf("copies to %s are still held back after the refusal", other.repo)
				}
				again()
			}

			release()
			giveUp(t, nas)
		})
	}
}

func TestASharedRepositoryIsNotGivenUpDuringItsUpkeep(t *testing.T) {
	nas, _, _ := sharedPair(t)
	setUpShared(t, nas)
	if !nas.svc.sharedUpkeep.take() {
		t.Fatal("an upkeep runs already")
	}
	if _, err := nas.svc.GiveUpSharedRepo(context.Background()); !errors.Is(err, errGiveUpDuringUpkeep) {
		t.Fatalf("err = %v, want %v", err, errGiveUpDuringUpkeep)
	}
	nas.svc.sharedUpkeep.done()
	giveUp(t, nas)
}

func TestANewSharedRepositoryTakesTheOldMembersAfterOneWasGivenUp(t *testing.T) {
	nas, tower, _ := sharedPair(t)
	setUpShared(t, nas)
	joined(t, nas, tower)
	comeBack := goesAway(t, tower, nas)
	giveUp(t, nas)
	setUpShared(t, nas)
	comeBack()

	joined(t, nas, tower)
	if got, user := htpasswdUsers(t, nas), joinOf(t, tower, store.SharedJoinOut, nas).User; !slices.Contains(got, user) {
		t.Errorf("logins %v, want tower's new one %q", got, user)
	}
	if untold := nas.svc.tellGivenUp(context.Background()); len(untold) != 0 {
		t.Errorf("%v still to tell after joining the new one", untold)
	}
	if got := joinOf(t, tower, store.SharedJoinOut, nas).State; got != store.SharedJoinJoined {
		t.Errorf("tower's join is %s, want %s", got, store.SharedJoinJoined)
	}
}

func TestGivingUpARepositoryAnotherServerTookOverTellsItsMembersNothing(t *testing.T) {
	nas, tower, cube, _, _ := heldByCube(t, "5f3c0a1e", true)
	cube.svc.tellSharedHolders(context.Background())

	if untold := giveUp(t, nas); len(untold) != 0 {
		t.Errorf("%v did not hear, want nobody to be told", untold)
	}
	if _, err := nas.svc.sharedServerView(context.Background()); !errors.Is(err, errNoSharedRepo) {
		t.Errorf("the card answers %v, want %v", err, errNoSharedRepo)
	}
	if got := joinOf(t, tower, store.SharedJoinOut, cube).State; got != store.SharedJoinJoined {
		t.Errorf("tower's join is %s, want it to stay with cube", got)
	}
}

func TestTheOwnerGivesItsSharedRepositoryUpOnItsCard(t *testing.T) {
	nas, _, _ := sharedPair(t)
	setUpShared(t, nas)
	if code, out := nas.do(t, http.MethodDelete, "/api/shared-repo", nil); code != http.StatusOK || out["ok"] != true || out["untold"] == nil {
		t.Fatalf("DELETE: %d %v", code, out)
	}
	if code, out := nas.do(t, http.MethodGet, "/api/shared-repo", nil); code != http.StatusOK || out["server"] != nil {
		t.Fatalf("GET afterwards: %d %v, want no server", code, out)
	}
	if _, out := nas.do(t, http.MethodDelete, "/api/shared-repo", nil); out["ok"] == true || out["error"] != errNoSharedRepo.Error() {
		t.Fatalf("a second time: %v", out)
	}
}
