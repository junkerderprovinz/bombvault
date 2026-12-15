package api

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/restickey"
	"github.com/junkerderprovinz/bombvault/internal/secret"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// checkingRepos blocks Check until release is closed and notes when a prune
// starts while a check is still reading.
type checkingRepos struct {
	agingRepos
	started     chan struct{}
	release     chan struct{}
	mu2         sync.Mutex
	checking    bool
	overlapping bool
}

func (c *checkingRepos) Check(context.Context, string, restic.Mode) error {
	c.mu2.Lock()
	c.checking = true
	c.mu2.Unlock()
	close(c.started)
	<-c.release
	c.mu2.Lock()
	c.checking = false
	c.mu2.Unlock()
	return nil
}

func (c *checkingRepos) Prune(ctx context.Context, repo string, m restic.Mode) error {
	c.mu2.Lock()
	if c.checking {
		c.overlapping = true
	}
	c.mu2.Unlock()
	return c.agingRepos.Prune(ctx, repo, m)
}

func TestPruneOfAReceivedRepoWaitsForItsRunningCheck(t *testing.T) {
	home := newInstance(t, "home", strings.Repeat("a1", 32))
	repos := &checkingRepos{started: make(chan struct{}), release: make(chan struct{})}
	home.svc.engine = repos
	if _, err := home.st.MutateSettings(func(s *store.Settings) error { s.RetentionKeepLast = 3; return nil }); err != nil {
		t.Fatal(err)
	}
	nodeKey := strings.Repeat("b2", 32)
	keyEnc, err := secret.Encrypt(home.svc.cfg.AppKey, []byte(nodeKey))
	if err != nil {
		t.Fatal(err)
	}
	passwordEnc, err := secret.Encrypt(home.svc.cfg.AppKey, []byte(restickey.Derive(nodeKey)))
	if err != nil {
		t.Fatal(err)
	}
	n := store.Node{ID: "aabbccddeeff00", Name: "vps", AppKeyEnc: keyEnc, RelayMode: "project", CreatedAt: 1, AdoptedAt: 1}
	if err := home.st.AddNode(n); err != nil {
		t.Fatal(err)
	}
	rr := store.ReceivedRepo{ID: nodeRepoID(n.ID, "containers"), NodeID: n.ID, Name: "vps containers", Repo: "rest:https://backup.example.org/vps/containers",
		ResticPasswordEnc: passwordEnc, Enabled: true}
	if _, err := home.st.CreateReceivedRepo(rr); err != nil {
		t.Fatal(err)
	}

	checked := make(chan struct{})
	go func() {
		defer close(checked)
		_, _ = home.svc.receiverCheckExclusive(context.Background(), rr, false)
	}()
	<-repos.started

	pruned := make(chan error, 1)
	go func() { pruned <- home.svc.pruneNodeSection(context.Background(), n, "containers") }()
	time.Sleep(300 * time.Millisecond)
	close(repos.release)
	<-checked
	select {
	case err := <-pruned:
		if err != nil {
			t.Fatalf("prune: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the prune never ran after the check ended")
	}
	repos.mu2.Lock()
	defer repos.mu2.Unlock()
	if repos.overlapping {
		t.Error("the prune started while a check was still reading the repository")
	}
}
