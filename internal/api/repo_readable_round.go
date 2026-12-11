package api

import (
	"context"
	"log"
	"maps"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// relaxQueue holds, per domain, the repositories the items of a round wrote to
// and left for the round's end to make readable.
type relaxQueue struct {
	mu sync.Mutex
	// repos maps a domain to its queued repositories, keyed by cleaned path.
	repos map[string]map[string]string
}

func (q *relaxQueue) add(domain, repo string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.repos == nil {
		q.repos = map[string]map[string]string{}
	}
	if q.repos[domain] == nil {
		q.repos[domain] = map[string]string{}
	}
	q.repos[domain][filepath.Clean(repo)] = repo
}

// take empties the domain's queue and returns what it held.
func (q *relaxQueue) take(domain string) []string {
	q.mu.Lock()
	defer q.mu.Unlock()
	repos := slices.Sorted(maps.Values(q.repos[domain]))
	delete(q.repos, domain)
	return repos
}

func (q *relaxQueue) drop(domain, repo string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	delete(q.repos[domain], filepath.Clean(repo))
}

// relaxAfterBackup keeps repo copyable off-box by a non-root user once an
// item's backup has written to it. Inside a round the walk waits for the
// round's end: on a slow share one walk of a large repository takes minutes,
// and a round would otherwise pay it once per item. The backup before a
// restore carries the round's flag, but no round end follows it.
func (s *Service) relaxAfterBackup(ctx context.Context, domain, repo string) {
	if bulkReplicateSuppressed(ctx) && !isBeforeRestore(ctx) {
		s.roundRelax.add(domain, repo)
		return
	}
	relaxRepo(repo, s.cfg.DataDir)
}

// relaxRoundRepos makes each repository the domain's round wrote to readable,
// once however many of its items wrote there.
func (s *Service) relaxRoundRepos(domain string) {
	for _, repo := range s.roundRelax.take(domain) {
		start := time.Now()
		relaxRepo(repo, s.cfg.DataDir)
		if took := time.Since(start); took >= slowBackupStep {
			log.Printf("api: %s: making a repository readable after the round took %s", domain, took.Round(time.Second)) //nolint:gosec // G706: domain is a fixed literal
		}
	}
}
