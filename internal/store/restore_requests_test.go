package store_test

import (
	"errors"
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

func newRestoreRequest(t *testing.T, r *store.Repo, keyID string, now int64) store.RestoreRequest {
	t.Helper()
	req, err := r.CreateRestoreRequest(store.RestoreRequest{
		KeyID: keyID, KeyLabel: "Laptop", Domain: "containers", ItemID: "t1", ItemName: "plex",
		SnapshotID: "abcdef12", Target: "replace", BackupFirst: true,
	}, now, store.RestoreRequestTTL)
	if err != nil {
		t.Fatalf("CreateRestoreRequest: %v", err)
	}
	return req
}

func TestRestoreRequestStartsPendingAndExpires(t *testing.T) {
	r := newMCPRepo(t)
	req := newRestoreRequest(t, r, "k1", 1000)
	if req.State != store.RestoreRequestPending || req.ExpiresAt != 1000+store.RestoreRequestTTL {
		t.Fatalf("new request = %+v", req)
	}
	got, err := r.PendingRestoreRequests(1000 + store.RestoreRequestTTL - 1)
	if err != nil || len(got) != 1 || got[0].ID != req.ID {
		t.Fatalf("pending before expiry = %v, %v", got, err)
	}
	got, err = r.PendingRestoreRequests(1000 + store.RestoreRequestTTL)
	if err != nil || len(got) != 0 {
		t.Fatalf("pending at expiry = %v, %v", got, err)
	}
}

func TestRestoreRequestCanBeDecidedOnce(t *testing.T) {
	r := newMCPRepo(t)
	req := newRestoreRequest(t, r, "k1", 1000)

	decided, err := r.DecideRestoreRequest(req.ID, store.RestoreRequestApproved, "owner", 1100)
	if err != nil || decided.State != store.RestoreRequestApproved || decided.DecidedAt != 1100 || decided.DecidedBy != "owner" {
		t.Fatalf("approve = %+v, %v", decided, err)
	}
	if _, err := r.DecideRestoreRequest(req.ID, store.RestoreRequestApproved, "owner", 1101); !errors.Is(err, store.ErrRestoreRequestSettled) {
		t.Fatalf("second approve gave %v, want ErrRestoreRequestSettled", err)
	}
	if _, err := r.DecideRestoreRequest(req.ID, store.RestoreRequestDeclined, "owner", 1102); !errors.Is(err, store.ErrRestoreRequestSettled) {
		t.Fatalf("decline after approve gave %v, want ErrRestoreRequestSettled", err)
	}
}

func TestExpiredRestoreRequestCannotBeDecided(t *testing.T) {
	r := newMCPRepo(t)
	req := newRestoreRequest(t, r, "k1", 1000)
	_, err := r.DecideRestoreRequest(req.ID, store.RestoreRequestApproved, "owner", 1000+store.RestoreRequestTTL)
	if !errors.Is(err, store.ErrRestoreRequestExpired) {
		t.Fatalf("approve after expiry gave %v, want ErrRestoreRequestExpired", err)
	}
	got, err := r.GetRestoreRequest(req.ID)
	if err != nil || got.State != store.RestoreRequestPending {
		t.Fatalf("the row is %+v, %v; expiry is read from the clock, not stored", got, err)
	}
}

func TestUnknownRestoreRequestIsNotFound(t *testing.T) {
	r := newMCPRepo(t)
	if _, err := r.GetRestoreRequest("nope"); !errors.Is(err, store.ErrRestoreRequestNotFound) {
		t.Fatalf("get gave %v", err)
	}
	if _, err := r.DecideRestoreRequest("nope", store.RestoreRequestDeclined, "owner", 1); !errors.Is(err, store.ErrRestoreRequestNotFound) {
		t.Fatalf("decide gave %v", err)
	}
}

func TestReopenedRestoreRequestCanBeDecidedAgain(t *testing.T) {
	r := newMCPRepo(t)
	req := newRestoreRequest(t, r, "k1", 1000)
	if _, err := r.DecideRestoreRequest(req.ID, store.RestoreRequestApproved, "owner", 1100); err != nil {
		t.Fatal(err)
	}
	if err := r.ReopenRestoreRequest(req.ID); err != nil {
		t.Fatal(err)
	}
	got, err := r.GetRestoreRequest(req.ID)
	if err != nil || got.State != store.RestoreRequestPending || got.DecidedAt != 0 || got.DecidedBy != "" {
		t.Fatalf("after reopen = %+v, %v", got, err)
	}
}

func TestRestoreRequestsPerKeyAreCapped(t *testing.T) {
	r := newMCPRepo(t)
	for i := 0; i < store.RestoreRequestsPerKey; i++ {
		newRestoreRequest(t, r, "k1", 1000)
	}
	_, err := r.CreateRestoreRequest(store.RestoreRequest{KeyID: "k1", Domain: "containers", ItemName: "x", Target: "replace"}, 1000, store.RestoreRequestTTL)
	if !errors.Is(err, store.ErrRestoreRequestLimit) {
		t.Fatalf("one over the cap gave %v", err)
	}
	if _, err := r.CreateRestoreRequest(store.RestoreRequest{KeyID: "k2", Domain: "containers", ItemName: "x", Target: "replace"}, 1000, store.RestoreRequestTTL); err != nil {
		t.Fatalf("another key is held to the cap too: %v", err)
	}
	if _, err := r.CreateRestoreRequest(store.RestoreRequest{KeyID: "k1", Domain: "containers", ItemName: "x", Target: "replace"}, 1000+store.RestoreRequestTTL, store.RestoreRequestTTL); err != nil {
		t.Fatalf("expired requests still count against the cap: %v", err)
	}
}

func TestOldDecidedRestoreRequestsArePrunedOnCreate(t *testing.T) {
	r := newMCPRepo(t)
	old := newRestoreRequest(t, r, "k1", 1000)
	later := int64(1000 + 40*86400)
	newRestoreRequest(t, r, "k1", later)
	if _, err := r.GetRestoreRequest(old.ID); !errors.Is(err, store.ErrRestoreRequestNotFound) {
		t.Fatalf("a request older than the keep time is still there: %v", err)
	}
}

func TestMCPKeyMayRequestRestoresOnlyWhenSet(t *testing.T) {
	r := newMCPRepo(t)
	key := addMCPKey(t, r, "k1", "Laptop", true, 1000)
	if key.CanRequestRestores {
		t.Fatal("a new key may request restores")
	}
	if err := r.SetMCPKeyCanRequestRestores("k1", true, 100); err != nil {
		t.Fatal(err)
	}
	got, err := r.GetMCPKey("k1")
	if err != nil || !got.CanRequestRestores {
		t.Fatalf("after set = %+v, %v", got, err)
	}
	if err := r.SetMCPKeyCanRequestRestores("missing", true, 100); !errors.Is(err, store.ErrMCPKeyNotFound) {
		t.Fatalf("unknown key gave %v", err)
	}
}

func TestTurningTheSwitchOffWithdrawsPendingRequests(t *testing.T) {
	r := newMCPRepo(t)
	addMCPKey(t, r, "k1", "Laptop", true, 1000)
	addMCPKey(t, r, "k2", "Desktop", true, 1000)
	if err := r.SetMCPKeyCanRequestRestores("k1", true, 1001); err != nil {
		t.Fatal(err)
	}
	mine := newRestoreRequest(t, r, "k1", 1002)
	other := newRestoreRequest(t, r, "k2", 1002)

	if err := r.SetMCPKeyCanRequestRestores("k1", false, 1003); err != nil {
		t.Fatal(err)
	}
	got, err := r.GetRestoreRequest(mine.ID)
	if err != nil || got.State != store.RestoreRequestWithdrawn {
		t.Fatalf("request of the key = %+v, %v, want withdrawn", got, err)
	}
	if _, err := r.DecideRestoreRequest(mine.ID, store.RestoreRequestApproved, "me", 1004); !errors.Is(err, store.ErrRestoreRequestSettled) {
		t.Fatalf("approving a withdrawn request gave %v", err)
	}
	if got, _ := r.GetRestoreRequest(other.ID); got.State != store.RestoreRequestPending {
		t.Fatalf("another key's request = %q, want pending", got.State)
	}
}

func TestRevokingAKeyWithdrawsPendingRequests(t *testing.T) {
	r := newMCPRepo(t)
	addMCPKey(t, r, "k1", "Laptop", true, 1000)
	q := newRestoreRequest(t, r, "k1", 1002)

	if err := r.RevokeMCPKey("k1", "user", 1003); err != nil {
		t.Fatal(err)
	}
	if got, _ := r.GetRestoreRequest(q.ID); got.State != store.RestoreRequestWithdrawn {
		t.Fatalf("request of a revoked key = %q, want withdrawn", got.State)
	}
	pending, err := r.PendingRestoreRequests(1004)
	if err != nil || len(pending) != 0 {
		t.Fatalf("pending = %v, %v, want none", pending, err)
	}
}
