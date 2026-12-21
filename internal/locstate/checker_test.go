package locstate_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/errcode"
	"github.com/junkerderprovinz/bombvault/internal/locstate"
)

// probeFunc lets a test answer for a kind of location.
type probeFunc func(ctx context.Context, loc locstate.Location) error

func (f probeFunc) Probe(ctx context.Context, loc locstate.Location) error { return f(ctx, loc) }

// clock is a time the test moves by hand.
type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func newChecker(t *testing.T, answer probeFunc) (*locstate.Checker, *clock) {
	t.Helper()
	c := &clock{now: time.Unix(1_800_000_000, 0)}
	return locstate.NewChecker(map[locstate.Kind]locstate.Probe{locstate.KindRepo: answer}, locstate.Options{
		Timeout: time.Second,
		Every:   15 * time.Minute,
		Now:     c.Now,
	}), c
}

func repo(id string) locstate.Location {
	return locstate.Location{ID: id, Kind: locstate.KindRepo, Where: "s3:host/bucket", Scheduled: true, Domains: []string{"containers"}}
}

func TestALocationThatAnswersIsConnectedAndSaysWhenItWasChecked(t *testing.T) {
	c, now := newChecker(t, func(context.Context, locstate.Location) error { return nil })
	got := c.Check(context.Background(), repo("destination:a"))
	if got.State != locstate.OK || got.Reason != "" || got.Code != "" {
		t.Fatalf("got %+v, want ok without a reason", got)
	}
	if got.At != now.Now().Unix() {
		t.Fatalf("checked at %d, want %d", got.At, now.Now().Unix())
	}
	kept, ok := c.Result("destination:a")
	if !ok || kept != got {
		t.Fatalf("kept %+v %v, want %+v", kept, ok, got)
	}
}

func TestTheStateFollowsWhatTheFailureWas(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want locstate.State
		code string
	}{
		{"wrong key", errors.New("Fatal: wrong password or no key found"), locstate.AuthFailed, errcode.WrongPassword},
		{"refused login", errors.New("unable to open config file: Stat: Access Denied."), locstate.AuthFailed, errcode.StorageAccess},
		{"refused ssh key", errors.New("root@nas: Permission denied (publickey,password)."), locstate.AuthFailed, errcode.SSHAuth},
		{"expired cloud sign-in", errors.New("couldn't fetch token: invalid_grant"), locstate.AuthFailed, errcode.CloudSignIn},
		{"read-only folder", errors.New("open /mnt/x/locks/a: permission denied"), locstate.AuthFailed, errcode.PermissionDenied},
		{"no network", errors.New("dial tcp 10.0.0.5:8000: connect: connection refused"), locstate.Unreachable, errcode.NetworkFailed},
		{"unknown host", errors.New("dial tcp: lookup nas.example: no such host"), locstate.Unreachable, errcode.DNSFailed},
		{"full disk", errors.New("write config: no space left on device"), locstate.Full, errcode.DiskFull},
		{"measured full", locstate.ErrFull, locstate.Full, errcode.DiskFull},
		{"something else", errors.New("the server said something odd"), locstate.Unreachable, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := newChecker(t, func(context.Context, locstate.Location) error { return tc.err })
			got := c.Check(context.Background(), repo("target:t"))
			if got.State != tc.want || got.Code != tc.code {
				t.Fatalf("got %s %q, want %s %q", got.State, got.Code, tc.want, tc.code)
			}
			if got.Reason == "" {
				t.Fatal("a failure carries its reason")
			}
		})
	}
}

func TestTheReasonGoesThroughTheScrub(t *testing.T) {
	c := locstate.NewChecker(map[locstate.Kind]locstate.Probe{
		locstate.KindRepo: probeFunc(func(context.Context, locstate.Location) error {
			return errors.New("rest:https://user:secret@nas/repo: connection refused")
		}),
	}, locstate.Options{Timeout: time.Second, Scrub: func(err error) string {
		return strings.ReplaceAll(err.Error(), "secret", "***")
	}})
	got := c.Check(context.Background(), repo("target:t"))
	if strings.Contains(got.Reason, "secret") || !strings.Contains(got.Reason, "***") {
		t.Fatalf("reason %q kept the password", got.Reason)
	}
}

func TestAProbeThatHangsEndsAtTheTimeout(t *testing.T) {
	c := locstate.NewChecker(map[locstate.Kind]locstate.Probe{
		locstate.KindRepo: probeFunc(func(ctx context.Context, _ locstate.Location) error {
			<-ctx.Done()
			return ctx.Err()
		}),
	}, locstate.Options{Timeout: 20 * time.Millisecond})
	start := time.Now()
	got := c.Check(context.Background(), repo("target:slow"))
	if time.Since(start) > 5*time.Second {
		t.Fatal("the check did not stop at its timeout")
	}
	if got.State != locstate.Unreachable || got.Code != errcode.Timeout {
		t.Fatalf("got %s %q, want unreachable with the timeout code", got.State, got.Code)
	}
}

func TestAKindWithoutAProbeIsUnknown(t *testing.T) {
	c, _ := newChecker(t, func(context.Context, locstate.Location) error { return nil })
	got := c.Check(context.Background(), locstate.Location{ID: "path:x", Kind: locstate.KindLocal})
	if got.State != locstate.Unknown {
		t.Fatalf("got %s, want unknown", got.State)
	}
}

func TestTwoChecksOfOneLocationAtOnceProbeItOnce(t *testing.T) {
	var calls atomic.Int32
	release := make(chan struct{})
	c, _ := newChecker(t, func(context.Context, locstate.Location) error {
		calls.Add(1)
		<-release
		return nil
	})
	var wg sync.WaitGroup
	results := make([]locstate.Result, 2)
	for i := range results {
		wg.Go(func() { results[i] = c.Check(context.Background(), repo("destination:a")) })
	}
	for calls.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(20 * time.Millisecond)
	close(release)
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("probed %d times, want once", calls.Load())
	}
	if results[0] != results[1] {
		t.Fatalf("the two answers differ: %+v and %+v", results[0], results[1])
	}
}

// counting answers ok and counts the probes of each location.
type counting struct {
	mu    sync.Mutex
	calls map[string]int
}

func (p *counting) Probe(_ context.Context, loc locstate.Location) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.calls == nil {
		p.calls = map[string]int{}
	}
	p.calls[loc.ID]++
	return nil
}

func (p *counting) count(id string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls[id]
}

func sweepChecker() (*locstate.Checker, *counting, *clock) {
	p := &counting{}
	c := &clock{now: time.Unix(1_800_000_000, 0)}
	return locstate.NewChecker(map[locstate.Kind]locstate.Probe{locstate.KindRepo: p}, locstate.Options{
		Timeout: time.Second, Every: 15 * time.Minute, Now: c.Now,
	}), p, c
}

func TestASweepChecksEveryLocationNotCheckedYet(t *testing.T) {
	c, p, _ := sweepChecker()
	c.Sweep(context.Background(), []locstate.Location{repo("a"), repo("b")})
	if p.count("a") != 1 || p.count("b") != 1 {
		t.Fatalf("probes %v, want one of each", p.calls)
	}
	c.Sweep(context.Background(), []locstate.Location{repo("a"), repo("b")})
	if p.count("a") != 1 {
		t.Fatal("a fresh result was checked again")
	}
}

func TestASweepChecksAgainOnceTheResultIsOld(t *testing.T) {
	c, p, now := sweepChecker()
	c.Sweep(context.Background(), []locstate.Location{repo("a")})
	now.add(14 * time.Minute)
	c.Sweep(context.Background(), []locstate.Location{repo("a")})
	if p.count("a") != 1 {
		t.Fatal("checked again before its interval")
	}
	now.add(time.Minute)
	c.Sweep(context.Background(), []locstate.Location{repo("a")})
	if p.count("a") != 2 {
		t.Fatalf("checked %d times, want twice after the interval", p.count("a"))
	}
}

func TestASweepLeavesABusyLocationForLater(t *testing.T) {
	c, p, _ := sweepChecker()
	busy := repo("a")
	busy.Busy = true
	c.Sweep(context.Background(), []locstate.Location{busy})
	if p.count("a") != 0 {
		t.Fatal("a location was checked while a backup ran on it")
	}
	c.Sweep(context.Background(), []locstate.Location{repo("a")})
	if p.count("a") != 1 {
		t.Fatal("the location was not checked once the backup ended")
	}
}

func TestASweepLeavesASwitchedOffLocationAlone(t *testing.T) {
	c, p, _ := sweepChecker()
	off := repo("a")
	off.Scheduled = false
	c.Sweep(context.Background(), []locstate.Location{off})
	if p.count("a") != 0 {
		t.Fatal("a switched-off location was checked on the schedule")
	}
}

func TestAnEditedLocationIsCheckedAgain(t *testing.T) {
	c, p, _ := sweepChecker()
	c.Sweep(context.Background(), []locstate.Location{repo("a")})
	edited := repo("a")
	edited.Version = "new sign-in"
	c.Sweep(context.Background(), []locstate.Location{edited})
	if p.count("a") != 2 {
		t.Fatalf("checked %d times, want again after the edit", p.count("a"))
	}
}

func TestARunOnASectionMakesItsLocationsDue(t *testing.T) {
	c, p, now := sweepChecker()
	other := repo("b")
	other.Domains = []string{"vms"}
	c.Sweep(context.Background(), []locstate.Location{repo("a"), other})
	now.add(time.Minute)
	c.Ran("containers")
	c.Sweep(context.Background(), []locstate.Location{repo("a"), other})
	if p.count("a") != 2 {
		t.Fatal("the location was not checked after a run on its section")
	}
	if p.count("b") != 1 {
		t.Fatal("a location of another section was checked")
	}
}

func TestACheckByHandTakesTheSwitchedOffLocationToo(t *testing.T) {
	c, p, _ := sweepChecker()
	off := repo("a")
	off.Scheduled = false
	c.Check(context.Background(), off)
	if p.count("a") != 1 {
		t.Fatal("a check by hand left the switched-off location out")
	}
}

func TestTheScheduleSweepsUntilItIsStopped(t *testing.T) {
	c, p, _ := sweepChecker()
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() {
		c.Run(ctx, time.Millisecond, func() ([]locstate.Location, error) { return []locstate.Location{repo("a")}, nil })
		close(stopped)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for p.count("a") == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the schedule never checked the location")
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("the schedule kept going after its context ended")
	}
}

func TestTheScheduleWakesForACheckSoon(t *testing.T) {
	c, p, now := sweepChecker()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	listed := make(chan struct{}, 10)
	go c.Run(ctx, time.Hour, func() ([]locstate.Location, error) {
		listed <- struct{}{}
		return []locstate.Location{repo("a")}, nil
	})
	<-listed
	for p.count("a") == 0 {
		time.Sleep(time.Millisecond)
	}
	now.add(time.Minute)
	c.Ran("containers")
	c.Soon()
	select {
	case <-listed:
	case <-time.After(5 * time.Second):
		t.Fatal("the schedule did not wake for Soon")
	}
}
