package api

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/restic"
)

// errExpiredSignIn is what the restic layer returns when the provider refuses
// the remote's refresh token. The text is restic's last line, which names only
// rclone's exit, so the mark is what carries the refusal.
var errExpiredSignIn = fmt.Errorf("%w: restic cat failed: error talking HTTP to rclone: exit status 1", restic.ErrSignInRefused)

// refusedEngine fails every call with err and counts the restic runs it was
// asked for.
type refusedEngine struct {
	ResticEngine
	err  error
	runs int
	init int
}

func (e *refusedEngine) RepoOpens(context.Context, string, restic.Mode) bool {
	e.runs++
	return false
}

func (e *refusedEngine) RepoOpensErr(context.Context, string, restic.Mode) error {
	e.runs++
	return e.err
}

func (e *refusedEngine) Init(context.Context, string, restic.Mode) error {
	e.runs++
	e.init++
	return e.err
}

func newRefusedSvc(t *testing.T, err error) (*Service, *refusedEngine) {
	t.Helper()
	svc, _, _ := newProbeSvc(t, nil)
	svc.cfg.DataDir = t.TempDir()
	eng := &refusedEngine{err: err}
	svc.engine = eng
	return svc, eng
}

func TestAnExpiredCloudSignInCreatesNoRepository(t *testing.T) {
	svc, eng := newRefusedSvc(t, errExpiredSignIn)

	if err := svc.EnsureRepo(context.Background(), "rclone:jottacloud:bv/containers", restic.Mode{}); err == nil {
		t.Fatal("EnsureRepo went through a refused sign-in")
	}
	if eng.init != 0 {
		t.Fatalf("restic init ran %d times against a refused sign-in", eng.init)
	}
}

func TestARemoteWhoseSignInWasRefusedIsNotAskedAgainForTheNextItem(t *testing.T) {
	svc, eng := newRefusedSvc(t, errExpiredSignIn)
	ctx := context.Background()
	_ = svc.EnsureRepo(ctx, "rclone:jottacloud:bv/containers", restic.Mode{})
	first := eng.runs

	for _, repo := range []string{"rclone:jottacloud:bv/vms", "rclone:jottacloud:bv/files"} {
		if err := svc.EnsureRepo(ctx, repo, restic.Mode{}); err == nil {
			t.Fatalf("EnsureRepo(%s) went through while the sign-in rests", repo)
		}
	}
	if eng.runs != first {
		t.Fatalf("restic ran %d more times against a remote whose sign-in was refused", eng.runs-first)
	}
}

func TestAnotherRemoteIsAskedWhileOneSignInRests(t *testing.T) {
	svc, eng := newRefusedSvc(t, errExpiredSignIn)
	ctx := context.Background()
	_ = svc.EnsureRepo(ctx, "rclone:jottacloud:bv/containers", restic.Mode{})
	first := eng.runs

	_ = svc.EnsureRepo(ctx, "rclone:box:bv/containers", restic.Mode{})
	if eng.runs == first {
		t.Fatal("a refused sign-in of one remote kept another remote from being asked")
	}
}

func TestAChangedRcloneConfigWakesARestingSignIn(t *testing.T) {
	svc, eng := newRefusedSvc(t, errExpiredSignIn)
	ctx := context.Background()
	_ = svc.EnsureRepo(ctx, "rclone:jottacloud:bv/containers", restic.Mode{})
	first := eng.runs

	if err := svc.SetRcloneConf("[jottacloud]\ntype = jottacloud\ntoken = {\"refresh_token\":\"fresh\"}\n"); err != nil {
		t.Fatal(err)
	}
	_ = svc.EnsureRepo(ctx, "rclone:jottacloud:bv/containers", restic.Mode{})
	if eng.runs == first {
		t.Fatal("a new sign-in was not tried")
	}
}

func TestARestingSignInIsTriedAgainAfterAnHour(t *testing.T) {
	var r restingRemotes
	now := time.Now()
	r.rest("jottacloud", now)

	if !r.resting("jottacloud", now.Add(59*time.Minute)) {
		t.Fatal("the sign-in woke before the hour was up")
	}
	if r.resting("jottacloud", now.Add(61*time.Minute)) {
		t.Fatal("the sign-in still rests after an hour")
	}
}

func TestOtherFailuresLeaveTheRemoteAwake(t *testing.T) {
	svc, eng := newRefusedSvc(t, errors.New("Fatal: unable to open config file: connection reset by peer"))
	ctx := context.Background()
	_ = svc.EnsureRepo(ctx, "rclone:jottacloud:bv/containers", restic.Mode{})
	first := eng.runs

	_ = svc.EnsureRepo(ctx, "rclone:jottacloud:bv/vms", restic.Mode{})
	if eng.runs == first {
		t.Fatal("a failure that is not a sign-in made the remote rest")
	}
}
