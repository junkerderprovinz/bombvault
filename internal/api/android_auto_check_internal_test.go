package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/androidapps"
	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// watchedCheck counts the checks of a phone and lets a test decide how they end.
type watchedCheck struct {
	ResticEngine
	n   *atomic.Int32
	end func(ctx context.Context) error
}

func (e watchedCheck) CheckData(ctx context.Context, repo string, sample restic.Sample, mode restic.Mode) error {
	e.n.Add(1)
	if e.end != nil {
		return e.end(ctx)
	}
	return e.ResticEngine.CheckData(ctx, repo, sample, mode)
}

// checkedPhone is a phone with a backup that charges on a free Wi-Fi.
func checkedPhone(t *testing.T, end func(ctx context.Context) error) (f *resticFixture, set string, checks *atomic.Int32) {
	t.Helper()
	f = rootedPhone(t)
	f.write("photos", map[string]string{"one.jpg": "1"})
	set = f.fileSet("photos").ID
	f.backUpFolder(set)
	f.deviceState(androidapps.DeviceState{Charging: true, UnmeteredWifi: true, At: time.Now().UnixMilli()})
	checks = &atomic.Int32{}
	f.svc.engine = watchedCheck{f.svc.engine, checks, end}
	return f, set, checks
}

func (f *resticFixture) backUpFolder(set string) {
	f.t.Helper()
	if res := f.do(http.MethodPost, "/api/android/apps/backup", map[string]any{"folders": []string{set}}); res["ok"] != true {
		f.t.Fatalf("backup: %v", res)
	}
	f.runEnd()
	f.svc.WaitForSamples()
}

func (f *resticFixture) setCheck(body map[string]any) {
	f.t.Helper()
	if res := f.do(http.MethodPut, "/api/android/check", body); res["ok"] != true {
		f.t.Fatalf("setting %v: %v", body, res)
	}
}

func (f *resticFixture) lastCheck() *store.AndroidCheck {
	f.t.Helper()
	last, err := f.st.LastAndroidCheck("")
	if err != nil {
		f.t.Fatal(err)
	}
	return last
}

func TestABackupChecksItsPlaceOnceAMonth(t *testing.T) {
	now := time.Now()
	good := androidapps.DeviceState{Charging: true, UnmeteredWifi: true, At: now.UnixMilli()}
	for name, tc := range map[string]struct {
		last  time.Time
		phone androidapps.DeviceState
		off   bool
		want  int32
	}{
		"never checked":        {phone: good, want: 1},
		"checked 40 days ago":  {last: now.AddDate(0, 0, -40), phone: good, want: 1},
		"checked 20 days ago":  {last: now.AddDate(0, 0, -20), phone: good},
		"turned off":           {phone: good, off: true},
		"on battery":           {phone: androidapps.DeviceState{UnmeteredWifi: true, At: good.At}},
		"on mobile data":       {phone: androidapps.DeviceState{Charging: true, At: good.At}},
		"nothing known of now": {phone: androidapps.DeviceState{Charging: true, UnmeteredWifi: true, At: now.Add(-time.Hour).UnixMilli()}},
	} {
		t.Run(name, func(t *testing.T) {
			f, set, checks := checkedPhone(t, nil)
			f.deviceState(tc.phone)
			if !tc.last.IsZero() {
				if err := f.st.SaveAndroidCheck(store.AndroidCheck{At: tc.last.Unix()}); err != nil {
					t.Fatal(err)
				}
			}
			if tc.off {
				f.setCheck(map[string]any{"auto": false})
			}
			f.backUpFolder(set)
			if n := checks.Load(); n != tc.want {
				t.Fatalf("%d checks, want %d", n, tc.want)
			}
			if last := f.lastCheck(); tc.want > 0 && (last == nil || last.At < now.Unix() || last.Damaged || !last.Automatic) {
				t.Errorf("remembered %+v", last)
			}
		})
	}
}

func TestAFailedBackupChecksNothing(t *testing.T) {
	f, set, checks := checkedPhone(t, nil)
	if err := os.RemoveAll(filepath.Join(filepath.FromSlash(f.root), "src", "photos")); err != nil {
		t.Fatal(err)
	}
	f.do(http.MethodPost, "/api/android/apps/backup", map[string]any{"folders": []string{set}})
	phoneIsDone(t, func() bool { return !f.svc.androidJobNow().Running })
	f.svc.WaitForSamples()
	if n := checks.Load(); n != 0 || f.history()[0]["status"] != "failed" {
		t.Errorf("%d checks after %v", n, f.history()[0])
	}
}

func TestAPlaceThatCannotBeReadIsNotTakenForChecked(t *testing.T) {
	for name, end := range map[string]error{
		"not reached":  errors.New("restic check failed: Fatal: unable to open repository: dial tcp: no route to host"),
		"locked":       restic.ErrRepoLocked,
		"card pulled":  restic.ErrRepoDamaged,
		"wrong key":    restic.ErrWrongPassword,
		"lost halfway": errors.New("restic check failed: unexpected EOF"),
	} {
		t.Run(name, func(t *testing.T) {
			var f *resticFixture
			f, set, checks := checkedPhone(t, func(context.Context) error {
				if name == "card pulled" {
					repo, _ := f.repoOf("files")
					if err := os.Remove(filepath.Join(filepath.FromSlash(repo), "config")); err != nil {
						t.Error(err)
					}
				}
				return end
			})
			f.backUpFolder(set)
			if checks.Load() == 0 || f.lastCheck() != nil {
				t.Errorf("%d checks left %+v", checks.Load(), f.lastCheck())
			}
			if now := f.svc.androidCheckNow(); now.Running || now.Error != "" {
				t.Errorf("a check nobody asked for shows %+v", now)
			}
		})
	}
}

func TestADamagedPlaceIsRememberedWhoeverChecks(t *testing.T) {
	f, set, _ := checkedPhone(t, func(context.Context) error { return restic.ErrRepoDamaged })
	f.backUpFolder(set)
	if last := f.lastCheck(); last == nil || !last.Damaged || !last.Automatic {
		t.Fatalf("after the check of a month: %+v", last)
	}
	f.svc.engine = f.svc.engine.(watchedCheck).ResticEngine
	if end := f.checkEnd(); end["error"] != "" {
		t.Fatalf("check: %v", end)
	}
	answer := f.do(http.MethodGet, "/api/android/check?repo=", nil)
	if last := answer["last"].(map[string]any); last["damaged"] != false || last["automatic"] != false || last["at"].(float64) == 0 {
		t.Errorf("after a check by hand: %v", last)
	}
	if answer["auto"] != true {
		t.Errorf("checks by itself: %v", answer["auto"])
	}
}

func TestABackupWinsOverACheckThePhoneStartedByItself(t *testing.T) {
	began := make(chan struct{})
	f, set, _ := checkedPhone(t, func(ctx context.Context) error {
		close(began)
		<-ctx.Done()
		return ctx.Err()
	})
	start := func() {
		if res := f.do(http.MethodPost, "/api/android/apps/backup", map[string]any{"folders": []string{set}}); res["ok"] != true {
			t.Fatalf("backup: %v", res)
		}
	}
	start()
	<-began
	if n := f.svc.runningJobs(); n == 0 {
		t.Error("the phone may sleep during the check")
	}
	f.deviceState(androidapps.DeviceState{})
	start()
	f.runEnd()
	f.svc.WaitForSamples()
	if runs := f.history(); runs[0]["status"] != "success" || len(runs) != 3 {
		t.Errorf("runs %v", runs)
	}
	if last := f.lastCheck(); last != nil {
		t.Errorf("a check that gave way counts as %+v", last)
	}
}

func TestACheckStopsWhenThePhoneLeavesTheCharger(t *testing.T) {
	poll := checkWatchPoll
	checkWatchPoll = 5 * time.Millisecond
	t.Cleanup(func() { checkWatchPoll = poll })
	var f *resticFixture
	f, set, checks := checkedPhone(t, func(ctx context.Context) error {
		f.deviceState(androidapps.DeviceState{UnmeteredWifi: true, At: time.Now().UnixMilli()})
		<-ctx.Done()
		return ctx.Err()
	})
	f.backUpFolder(set)
	if checks.Load() != 1 || f.lastCheck() != nil {
		t.Errorf("%d checks left %+v", checks.Load(), f.lastCheck())
	}
}

func TestTheShareCountsForTheCheckOfAMonthToo(t *testing.T) {
	f, set, checks := checkedPhone(t, nil)
	var samples []string
	f.svc.engine = sampledEngine{f.svc.engine, &samples}
	f.setCheck(map[string]any{"percent": 100})
	f.backUpFolder(set)
	if checks.Load() != 1 || samples[0] != "100%" {
		t.Errorf("%d checks read %v, want one of 100%%", checks.Load(), samples)
	}
}

func TestACloudIsReadWithTheSameShare(t *testing.T) {
	f := rootedPhone(t)
	f.setCheck(map[string]any{"percent": 30})
	var samples []string
	f.svc.engine = readsNothing{sampledEngine{f.svc.engine, &samples}}
	f.svc.checkAndroidPlace(context.Background(), androidCheck{Repo: "cloud"}, "rclone:cloud:backups", restic.Mode{})
	if len(samples) != 1 || samples[0] != "30%" {
		t.Errorf("read %v of the cloud, want 30%%", samples)
	}
}

// readsNothing passes every check without touching the repository.
type readsNothing struct{ sampledEngine }

func (e readsNothing) CheckData(_ context.Context, _ string, sample restic.Sample, _ restic.Mode) error {
	*e.samples = append(*e.samples, sample.String())
	return nil
}

func TestTheSwitchAndTheShareAreSetApart(t *testing.T) {
	f := rootedPhone(t)
	want := func(auto bool, percent float64) {
		t.Helper()
		got := f.do(http.MethodGet, "/api/android/check?repo=", nil)
		if got["auto"] != auto || got["percent"] != percent {
			t.Errorf("by itself %v with %v%%, want %v with %v%%", got["auto"], got["percent"], auto, percent)
		}
	}
	want(true, 5)
	f.setCheck(map[string]any{"percent": 100})
	want(true, 100)
	f.setCheck(map[string]any{"auto": false})
	want(false, 100)
	for _, percent := range []int{-1, 0, 101} {
		rec := httptest.NewRecorder()
		body := strings.NewReader(fmt.Sprintf(`{"auto": true, "percent": %d}`, percent))
		f.h.Router().ServeHTTP(rec, jsonReq(http.MethodPut, "/api/android/check", body))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%d%% answers %d: %s", percent, rec.Code, rec.Body)
		}
	}
	want(false, 100)
}
