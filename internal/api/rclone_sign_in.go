package api

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// signInRest is how long a remote whose sign-in the provider refused is left
// alone. Jottacloud blocks an address that keeps sending it a dead token.
const signInRest = time.Hour

// signInRefusedMarkers are rclone's words for an OAuth token the provider
// refuses.
var signInRefusedMarkers = []string{"invalid_grant", "couldn't fetch token"}

func isSignInRefused(err error) bool {
	return err != nil && containsAny(strings.ToLower(err.Error()), signInRefusedMarkers)
}

// restingRemotes holds the rclone remotes whose sign-in was refused, so a
// round over many items asks the provider once instead of once per item.
type restingRemotes struct {
	mu    sync.Mutex
	since map[string]time.Time
}

func (r *restingRemotes) rest(remote string, now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.since == nil {
		r.since = map[string]time.Time{}
	}
	r.since[remote] = now
}

func (r *restingRemotes) resting(remote string, now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	since, ok := r.since[remote]
	return ok && now.Sub(since) < signInRest
}

// wake ends every rest, for a sign-in that may have been put right.
func (r *restingRemotes) wake() {
	r.mu.Lock()
	defer r.mu.Unlock()
	clear(r.since)
}

// remoteOfRcloneRepo is the remote a repository location reaches through
// rclone, "" for any other location.
func remoteOfRcloneRepo(repo string) string {
	rest, ok := strings.CutPrefix(strings.TrimSpace(repo), "rclone:")
	if !ok {
		return ""
	}
	remote, _, _ := strings.Cut(rest, ":")
	return remote
}

// errSignInResting refuses a run against a remote whose sign-in rests. cause
// is rclone's own message, set on the run that found the refusal.
type errSignInResting struct {
	remote string
	cause  error
}

func (e errSignInResting) Error() string {
	msg := fmt.Sprintf("%s refused the sign-in, so BombVault leaves it alone for an hour or until the sign-in changes. Sign in to it again under Settings, Storage locations", e.remote)
	if e.cause != nil {
		msg += ": " + e.cause.Error()
	}
	return msg
}

func (e errSignInResting) Unwrap() error { return e.cause }
