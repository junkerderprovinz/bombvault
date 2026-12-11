package api

import (
	"context"
	"errors"
	"net/http"
	"runtime"
	"testing"
)

type fakeImager struct {
	state    ImagerState
	err      error
	installs int
}

func (f *fakeImager) ImagerState(context.Context) ImagerState { return f.state }

func (f *fakeImager) InstallImager(context.Context) error {
	f.installs++
	if f.err == nil {
		f.state = ImagerReady
	}
	return f.err
}

func TestTheImagerStateFollowsItsSetup(t *testing.T) {
	f := newDiskFixture(t)
	if res := f.do(http.MethodGet, "/api/disks/imager", nil); res["state"] != string(ImagerReady) || res["os"] != runtime.GOOS {
		t.Errorf("with a disk source and no setup = %v, want ready on %s", res, runtime.GOOS)
	}
	f.svc.SetDiskSource(nil)
	if res := f.do(http.MethodGet, "/api/disks/imager", nil); res["state"] != string(ImagerUnsupported) {
		t.Errorf("without either = %v, want unsupported", res)
	}
	f.svc.SetImagerSetup(&fakeImager{state: ImagerMissing})
	if res := f.do(http.MethodGet, "/api/disks/imager", nil); res["state"] != string(ImagerMissing) {
		t.Errorf("with a setup = %v, want what it says", res)
	}
}

func TestInstallingTheImagerSaysWhetherItWorked(t *testing.T) {
	f := newDiskFixture(t)
	for _, c := range []struct {
		setup  *fakeImager
		ok     bool
		reason string
	}{
		{&fakeImager{state: ImagerMissing}, true, ""},
		{&fakeImager{state: ImagerMissing, err: ErrImagerRefused}, false, "refused"},
		{&fakeImager{state: ImagerMissing, err: errors.New("the service did not start")}, false, "failed"},
		{&fakeImager{state: ImagerAdminsOnly}, false, "admins-only"},
	} {
		f.svc.SetImagerSetup(c.setup)
		res := f.do(http.MethodPost, "/api/disks/imager/install", nil)
		if res["ok"] != c.ok || (c.reason != "" && res["reason"] != c.reason) {
			t.Errorf("install from %s with %v = %v", c.setup.state, c.setup.err, res)
		}
		if c.ok && res["state"] != string(ImagerReady) {
			t.Errorf("after an install = %v, want ready", res)
		}
		if c.reason == "admins-only" && c.setup.installs != 0 {
			t.Error("an account that is no administrator was sent to the admin prompt")
		}
	}
}
