package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/androidapps"
	"github.com/junkerderprovinz/bombvault/internal/errcode"
	"github.com/junkerderprovinz/bombvault/internal/restic"
)

// failedBackup backs up set, which has to fail, and returns its history row and
// what the job said.
func (f *resticFixture) failedBackup(set string) (row, failure map[string]any) {
	f.t.Helper()
	if res := f.do(http.MethodPost, "/api/android/apps/backup", map[string]any{"folders": []string{set}}); res["ok"] != true {
		f.t.Fatalf("backup: %v", res)
	}
	phoneIsDone(f.t, func() bool { return !f.svc.androidJobNow().Running })
	run := f.do(http.MethodGet, "/api/android/status", nil)["run"].(map[string]any)
	failures, _ := run["failures"].([]any)
	if len(failures) != 1 {
		f.t.Fatalf("failures %v", run)
	}
	return f.history()[0], failures[0].(map[string]any)
}

func TestAFailedBackupNamesItsReasonByCode(t *testing.T) {
	for name, tc := range map[string]struct {
		lose func(f *resticFixture, card string) string
		code string
	}{
		"the card is out": {func(_ *resticFixture, card string) string { return card }, codeCardMissing},
		"the folder is gone": {func(f *resticFixture, _ string) string {
			return f.svc.cfg.AndroidStorage + "/DCIM"
		}, codeSetPathMissing},
	} {
		t.Run(name, func(t *testing.T) {
			f, card := cardPhone(t)
			f.onPhone("DCIM/beach.jpg", "waves")
			_, set := f.placeOnCard(card + "/BombVault")
			if err := os.RemoveAll(filepath.FromSlash(tc.lose(f, card))); err != nil {
				t.Fatal(err)
			}
			row, failure := f.failedBackup(set)
			if row["errorCode"] != tc.code || row["errorItem"] != "DCIM" || row["error"] == "" {
				t.Errorf("history %v", row)
			}
			if failure["code"] != tc.code || failure["item"] != "DCIM" || failure["error"] != row["error"] {
				t.Errorf("job %v", failure)
			}
		})
	}
}

func TestTheReasonsAPhoneSeesHaveACode(t *testing.T) {
	for _, tc := range []struct {
		err  error
		code string
	}{
		{errCardMissing, codeCardMissing},
		{androidapps.ErrNoRoot, codeNoRoot},
		{errRunGoing, codeRunGoing},
		{fmt.Errorf("restic backup cancelled: %w", context.Canceled), codeCancelled},
		{fmt.Errorf("open: %w", restic.ErrWrongPassword), errcode.WrongPassword},
		{errors.New("dial tcp: lookup box: no such host"), errcode.DNSFailed},
		{errors.New("server responded with 401 Unauthorized"), errcode.StorageAccess},
		{errors.New("rest: status 401"), codeSignedOut},
		{errors.New("mkdir /storage/emulated/0/BombVault: permission denied"), errcode.PermissionDenied},
		{errors.New("pm list packages: exit status 255"), ""},
	} {
		if code := androidCode(tc.err); code != tc.code {
			t.Errorf("%v: %q, want %q", tc.err, code, tc.code)
		}
	}
}

func TestARefusedStartOnAPhoneHasACode(t *testing.T) {
	f, set, _ := checkedPhone(t, nil)
	f.svc.setAndroidJob(func(j *androidJob) { j.Running = true })
	if res := f.do(http.MethodPost, "/api/android/apps/backup", map[string]any{"folders": []string{set}}); res["ok"] != false || res["code"] != codeRunGoing {
		t.Errorf("got %v", res)
	}
}
