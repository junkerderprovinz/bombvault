package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/keydeposit"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// boxedTower is a server with a password that holds its key in a box, and attic
// as a member of its group.
func boxedTower(t *testing.T) (tower, attic *instance) {
	t.Helper()
	tower = boxInstanceNamed(t, "tower", strings.Repeat("a1", 32))
	attic = newInstance(t, "attic", strings.Repeat("b2", 32))
	groupOf(t, tower, attic)
	return tower, attic
}

func makeRecoveryCodes(t *testing.T, in *instance) []string {
	t.Helper()
	code, out := in.do(t, http.MethodPost, "/api/encryption/codes", map[string]any{})
	made, _ := out["codes"].([]any)
	if code != http.StatusOK || len(made) != 5 {
		t.Fatalf("new recovery codes: %d %v", code, out)
	}
	codes := make([]string, len(made))
	for i, c := range made {
		codes[i] = c.(string)
	}
	return codes
}

// mustHold gives keeper the deposit of owner.
func mustHold(t *testing.T, owner, keeper *instance) store.KeptDeposit {
	t.Helper()
	out := deposit(t, owner, keeper)
	held, found := kept(t, keeper, owner)
	if out["ok"] != true || !found || held.State != store.DepositHeld {
		t.Fatalf("the deposit: %v, the keeper holds %+v", out, held)
	}
	return held
}

// onlyKnow has every instance name just these capabilities, as an older one
// does.
func onlyKnow(t *testing.T, names ...string) (update func()) {
	t.Helper()
	was := peerCapabilities
	peerCapabilities = names
	t.Cleanup(func() { peerCapabilities = was })
	return func() { peerCapabilities = was }
}

// withSingleCode has owner go on from a version whose deposit with keeper opens
// with a code of its own, and returns the code.
func withSingleCode(t *testing.T, owner, keeper *instance) string {
	t.Helper()
	code, err := owner.svc.newDepositIdentity()
	if err != nil {
		t.Fatal(err)
	}
	single, _, err := owner.svc.depositForms()
	if err != nil {
		t.Fatal(err)
	}
	if state, err := owner.svc.sendDeposit(context.Background(), single, keeper.id(t), "attic", true, 0); err != nil || state != store.DepositHeld {
		t.Fatalf("the deposit of before: %q, %v", state, err)
	}
	return code
}

func renamed(t *testing.T, in *instance, name string) {
	t.Helper()
	if _, err := in.st.MutateSettings(func(s *store.Settings) error {
		s.VMsOffsite = "rest:https://box:8000/" + name
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func depositsOf(t *testing.T, in *instance) depositsView {
	t.Helper()
	view, err := in.svc.depositsOverview()
	if err != nil {
		t.Fatal(err)
	}
	return view
}

func kitIn(t *testing.T, held store.KeptDeposit, code string) (string, error) {
	t.Helper()
	plain, err := keydeposit.OpenWithServerCode(held.Deposit, code)
	if err != nil {
		return "", err
	}
	content, err := keydeposit.Unpack(plain)
	return content.Kit, err
}

func TestEachRecoveryCodeOfTheServerOpensItsDeposit(t *testing.T) {
	tower, attic := boxedTower(t)
	codes := makeRecoveryCodes(t, tower)
	out := deposit(t, tower, attic)
	held, _ := kept(t, attic, tower)
	if out["ok"] != true || out["recoveryCode"] != nil || held.Version != keydeposit.VersionCodes {
		t.Fatalf("the deposit: %v, the keeper holds version %d", out, held.Version)
	}
	for i, code := range codes {
		text, err := kitIn(t, held, code)
		if err != nil {
			t.Fatalf("code %d: %v", i+1, err)
		}
		if kit, err := readRecoveryKit(text); err != nil || kit.appKey != tower.appKey {
			t.Fatalf("code %d opens another kit: %v", i+1, err)
		}
	}
	if _, err := kitIn(t, held, testPassword); !errors.Is(err, keydeposit.ErrWrongCode) {
		t.Fatalf("the password: %v", err)
	}
	if view := depositsOf(t, tower); view.Codes != 5 || view.CodesNeeded || view.CodeSince != "" || view.Sent[0].State != store.DepositHeld || view.Sent[0].SingleCode {
		t.Fatalf("the overview: %+v", view)
	}
}

func TestADepositCarriesNoPasswordLockAndNoKey(t *testing.T) {
	tower, attic := boxedTower(t)
	makeRecoveryCodes(t, tower)
	held := mustHold(t, tower, attic)
	var parts struct {
		Seals map[string]json.RawMessage `json:"seals"`
	}
	if err := json.Unmarshal(held.Deposit, &parts); err != nil || parts.Seals["codes"] == nil {
		t.Fatalf("%.80s, %v", held.Deposit, err)
	}
	for _, name := range []string{"key", "passwords", "machine", "sealedTo"} {
		if parts.Seals[name] != nil {
			t.Errorf("the keeper holds %q of the key's file", name)
		}
	}
	if bytes.Contains(held.Deposit, []byte(tower.appKey)) || bytes.Contains(held.Deposit, tower.h.cfg.Box.Key()) {
		t.Error("the keeper holds the key in the clear")
	}
}

func TestADepositNeedsRecoveryCodesFirst(t *testing.T) {
	tower, attic := boxedTower(t)
	if out := deposit(t, tower, attic); out["ok"] != false || out["code"] != "deposit-codes-needed" {
		t.Fatalf("a deposit without codes: %v", out)
	}
	if _, found := kept(t, attic, tower); found {
		t.Fatal("the keeper was sent one")
	}
	makeRecoveryCodes(t, tower)
	mustHold(t, tower, attic)
}

func TestAUsedCodeDoesNotOpenTheRenewedDeposit(t *testing.T) {
	tower, attic := boxedTower(t)
	codes := tower.turnOnTwoFactor(t)
	first := mustHold(t, tower, attic)
	if got := tower.signInWithRecovery(t, codes[0]); got != http.StatusOK {
		t.Fatalf("the sign-in with a code: %d", got)
	}
	if view := depositsOf(t, tower); view.Codes != 4 || view.Sent[0].State != store.DepositStale {
		t.Fatalf("after a code was used: %+v", view)
	}
	tower.svc.RenewDeposits(context.Background())
	renewed, _ := kept(t, attic, tower)
	if bytes.Equal(renewed.Deposit, first.Deposit) {
		t.Fatal("the keeper holds the deposit from before")
	}
	if _, err := kitIn(t, renewed, codes[0]); !errors.Is(err, keydeposit.ErrWrongCode) {
		t.Fatalf("the used code: %v", err)
	}
	if _, err := kitIn(t, renewed, codes[1]); err != nil {
		t.Fatalf("an unused code: %v", err)
	}
	if view := depositsOf(t, tower); view.Sent[0].State != store.DepositHeld {
		t.Fatalf("after the renewal: %+v", view)
	}
}

func TestNewRecoveryCodesReachTheKeeperAtOnce(t *testing.T) {
	tower, attic := boxedTower(t)
	old := makeRecoveryCodes(t, tower)
	mustHold(t, tower, attic)
	codes := makeRecoveryCodes(t, tower)
	deadline := time.Now().Add(20 * time.Second)
	for {
		held, _ := kept(t, attic, tower)
		if _, err := kitIn(t, held, codes[0]); err == nil {
			if _, err := kitIn(t, held, old[0]); !errors.Is(err, keydeposit.ErrWrongCode) {
				t.Fatalf("a code from before: %v", err)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the keeper never got a deposit for the new codes")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func TestWithEveryCodeUsedTheKeeperGoesOnHoldingTheLastDeposit(t *testing.T) {
	tower, attic := boxedTower(t)
	codes := makeRecoveryCodes(t, tower)
	first := mustHold(t, tower, attic)
	for _, code := range codes {
		if err := tower.h.cfg.Box.UseCode(code); err != nil {
			t.Fatal(err)
		}
	}
	renamed(t, tower, "vms")
	tower.svc.RenewDeposits(context.Background())
	if held, _ := kept(t, attic, tower); !bytes.Equal(held.Deposit, first.Deposit) {
		t.Fatal("the keeper's deposit was replaced")
	}
	if view := depositsOf(t, tower); view.Codes != 0 || !view.CodesNeeded || view.Sent[0].State != store.DepositStale {
		t.Fatalf("the overview: %+v", view)
	}
	if out := deposit(t, tower, attic); out["code"] != "deposit-codes-needed" {
		t.Fatalf("asking again: %v", out)
	}
}

func TestAKeeperOfAnOlderVersionGoesOnGettingTheSingleCodesDeposit(t *testing.T) {
	update := onlyKnow(t, keyDepositCapability)
	tower, attic := boxedTower(t)
	code := withSingleCode(t, tower, attic)
	first, _ := kept(t, attic, tower)
	codes := makeRecoveryCodes(t, tower)

	renamed(t, tower, "vms")
	tower.svc.RenewDeposits(context.Background())
	held, _ := kept(t, attic, tower)
	if held.Version != keydeposit.VersionSingle || bytes.Equal(held.Deposit, first.Deposit) {
		t.Fatalf("the older keeper holds version %d, renewed %v", held.Version, !bytes.Equal(held.Deposit, first.Deposit))
	}
	if plain, err := keydeposit.Open(held.Deposit, code, held.Salt); err != nil || !strings.Contains(string(plain), "box:8000/vms") {
		t.Fatalf("the single code: %v", err)
	}
	if view := depositsOf(t, tower); view.CodeSince == "" || !view.Sent[0].SingleCode || view.Sent[0].State != store.DepositHeld {
		t.Fatalf("the overview: %+v", view)
	}

	update()
	tower.svc.RenewDeposits(context.Background())
	held, _ = kept(t, attic, tower)
	if _, err := kitIn(t, held, codes[4]); err != nil {
		t.Fatalf("a recovery code after the keeper's update: %v", err)
	}
	if _, found, err := tower.st.DepositIdentity(); err != nil || found {
		t.Fatalf("the single code is still kept: %v, %v", found, err)
	}
}

func TestTheSingleCodesDepositStaysUntilThereAreRecoveryCodes(t *testing.T) {
	tower, attic := boxedTower(t)
	code := withSingleCode(t, tower, attic)
	renamed(t, tower, "vms")
	tower.svc.RenewDeposits(context.Background())
	held, _ := kept(t, attic, tower)
	if plain, err := keydeposit.Open(held.Deposit, code, held.Salt); err != nil || !strings.Contains(string(plain), "box:8000/vms") {
		t.Fatalf("the single code: %v", err)
	}
	if view := depositsOf(t, tower); view.CodesNeeded {
		t.Fatalf("the overview asks for codes nothing waits for: %+v", view)
	}
}

func TestAKeeperOfAnOlderVersionIsNotGivenAFirstDepositItCannotKeep(t *testing.T) {
	onlyKnow(t, keyDepositCapability)
	tower, attic := boxedTower(t)
	makeRecoveryCodes(t, tower)
	if out := deposit(t, tower, attic); out["code"] != "keeper-too-old" {
		t.Fatalf("a deposit for an older instance: %v", out)
	}
	if _, found := kept(t, attic, tower); found {
		t.Fatal("the instance was sent a deposit")
	}
}

func TestTakingADepositBackLeavesTheRecoveryCodes(t *testing.T) {
	tower, attic := boxedTower(t)
	makeRecoveryCodes(t, tower)
	mustHold(t, tower, attic)
	if _, out := tower.do(t, http.MethodDelete, "/api/group/members/"+attic.id(t)+"/roles/keeper", nil); out["ok"] != true || out["told"] != true {
		t.Fatalf("taking it back: %v", out)
	}
	if _, found := kept(t, attic, tower); found {
		t.Fatal("the keeper still holds it")
	}
	if got := tower.h.cfg.Box.CodesLeft(); got != 5 {
		t.Fatalf("%d codes are left", got)
	}
}

// replaced has tower go and a fresh install ask attic for its deposit, which a
// person there allows.
func replaced(t *testing.T, tower, attic *instance, phrase, relayURL string) (fresh *instance, towerID string) {
	t.Helper()
	towerID = tower.id(t)
	tower.svc.StopGroup()
	fresh = newInstance(t, "fresh", strings.Repeat("c3", 32))
	joinGroup(t, fresh, relayURL, phrase)
	approveEachOther(t, fresh, attic)
	deadline := time.Now().Add(10 * time.Second)
	for !isMember(fresh, attic.id(t)) || !isMember(attic, fresh.id(t)) {
		if time.Now().After(deadline) {
			t.Fatal("the fresh install never reached the keeper")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if out := emergencyGroup(t, fresh, attic, towerID, "uuuuu-uuuuu-uuuuu-uuuuu", true); out["release"] != store.ReleaseAsked {
		t.Fatalf("the ask: %v", out)
	}
	decideRelease(t, attic, releasesOn(t, attic)[0].ID, "allow")
	return fresh, towerID
}

func TestAnyUnusedRecoveryCodeStartsTheEmergency(t *testing.T) {
	tower := boxInstanceNamed(t, "tower", strings.Repeat("a1", 32))
	attic := newInstance(t, "attic", strings.Repeat("b2", 32))
	phrase, relayURL := groupOf(t, tower, attic)
	codes := makeRecoveryCodes(t, tower)
	mustHold(t, tower, attic)
	fresh, towerID := replaced(t, tower, attic, phrase, relayURL)

	if out := emergencyGroup(t, fresh, attic, towerID, "uuuuu-uuuuu-uuuuu-uuuuu", false); out["code"] != "deposit-code" || out["release"] != store.ReleaseAllowed {
		t.Fatalf("a wrong code: %v", out)
	}
	out := emergencyGroup(t, fresh, attic, towerID, strings.ToUpper(codes[3]), false)
	if out["ok"] != true || out["release"] != store.ReleaseAllowed {
		t.Fatalf("the fourth code: %v", out)
	}
	fresh.svc.emergencyMu.Lock()
	got := fresh.svc.emergency.backupKey
	fresh.svc.emergencyMu.Unlock()
	if got != tower.appKey {
		t.Fatal("the emergency holds another key")
	}
}

func TestADepositOfAnOlderVersionStillStartsTheEmergencyWithItsOwnCode(t *testing.T) {
	tower := boxInstanceNamed(t, "tower", strings.Repeat("a1", 32))
	attic := newInstance(t, "attic", strings.Repeat("b2", 32))
	phrase, relayURL := groupOf(t, tower, attic)
	code := withSingleCode(t, tower, attic)
	fresh, towerID := replaced(t, tower, attic, phrase, relayURL)

	if out := emergencyGroup(t, fresh, attic, towerID, "uuuuu-uuuuu-uuuuu-uuuuu", false); out["code"] != "deposit-code" {
		t.Fatalf("a recovery code of the server: %v", out)
	}
	if out := emergencyGroup(t, fresh, attic, towerID, code, false); out["ok"] != true || out["release"] != store.ReleaseAllowed {
		t.Fatalf("the single code: %v", out)
	}
}
