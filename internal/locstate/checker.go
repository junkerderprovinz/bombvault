// Package locstate keeps the state of each storage location: whether it
// answers, refuses the sign-in, is full or cannot be reached, and when that
// was last checked. Each kind of location has a probe that only reads.
package locstate

import (
	"context"
	"errors"
	"log"
	"slices"
	"sync"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/errcode"
	"github.com/junkerderprovinz/bombvault/internal/restic"
)

// State is how a location stood at its last check.
type State string

const (
	OK          State = "ok"
	Unreachable State = "unreachable"
	AuthFailed  State = "auth"
	Full        State = "full"
	Unknown     State = "unknown"
)

// Kind picks the probe of a location.
type Kind string

const (
	// KindLocal is a folder on this host.
	KindLocal Kind = "local"
	// KindRepo is a restic backend, a rest-server on another BombVault included.
	KindRepo Kind = "repo"
	// KindRclone is a remote restic reaches through rclone.
	KindRclone Kind = "rclone"
)

// Result is the outcome of one check.
type Result struct {
	State State `json:"state"`
	// Code is the errcode of a failure, where it has one.
	Code   string `json:"code,omitempty"`
	Reason string `json:"reason,omitempty"`
	// At is when the check ran, in Unix seconds.
	At int64 `json:"at"`
}

// Location is a storage location as its probe needs it.
type Location struct {
	ID   string
	Kind Kind
	// Where is the folder of a local location and the repository address of a
	// remote one, its password included.
	Where string
	Mode  restic.Mode
	// Version changes with the address or the sign-in, so an edit is checked.
	Version string
	// Domains are the sections that write to the location.
	Domains []string
	// Busy is set while a run holds one of those sections.
	Busy bool
	// Scheduled is false for a switched-off location, checked by hand only.
	Scheduled bool
}

// Probe reaches one kind of location without writing to it. A nil error is
// a location that answers.
type Probe interface {
	Probe(ctx context.Context, loc Location) error
}

// Options tune a Checker. Every field has a default.
type Options struct {
	// Timeout bounds each probe.
	Timeout time.Duration
	// Every is how old a result may grow before the schedule checks again.
	Every time.Duration
	// Scrub turns a failure into the reason shown, without its secrets.
	Scrub func(error) string
	Now   func() time.Time
}

// Checker runs the probes and keeps their results in memory.
type Checker struct {
	probes map[Kind]Probe
	opts   Options

	mu       sync.Mutex
	results  map[string]kept
	inflight map[string]*flight
	ran      map[string]time.Time
	wake     chan struct{}
}

type kept struct {
	Result
	version string
}

type flight struct {
	done   chan struct{}
	result Result
}

// NewChecker returns a Checker with a probe for each kind it can reach.
func NewChecker(probes map[Kind]Probe, opts Options) *Checker {
	if opts.Timeout <= 0 {
		opts.Timeout = 75 * time.Second
	}
	if opts.Every <= 0 {
		opts.Every = 15 * time.Minute
	}
	if opts.Scrub == nil {
		opts.Scrub = func(err error) string { return err.Error() }
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return &Checker{probes: probes, opts: opts, results: map[string]kept{}, inflight: map[string]*flight{}, ran: map[string]time.Time{}, wake: make(chan struct{}, 1)}
}

// Check probes loc now and keeps the result. A check of loc already running
// is waited for instead of starting a second one.
func (c *Checker) Check(ctx context.Context, loc Location) Result {
	c.mu.Lock()
	if f, ok := c.inflight[loc.ID]; ok {
		c.mu.Unlock()
		<-f.done
		return f.result
	}
	f := &flight{done: make(chan struct{})}
	c.inflight[loc.ID] = f
	c.mu.Unlock()

	f.result = c.probe(ctx, loc)

	c.mu.Lock()
	c.results[loc.ID] = kept{Result: f.result, version: loc.Version}
	delete(c.inflight, loc.ID)
	c.mu.Unlock()
	close(f.done)
	return f.result
}

func (c *Checker) probe(ctx context.Context, loc Location) Result {
	at := c.opts.Now().Unix()
	p, ok := c.probes[loc.Kind]
	if !ok {
		return Result{State: Unknown, At: at}
	}
	ctx, cancel := context.WithTimeout(ctx, c.opts.Timeout)
	defer cancel()
	err := p.Probe(ctx, loc)
	if err == nil {
		return Result{State: OK, At: at}
	}
	code := errcode.ClassifyError(err)
	switch {
	case errors.Is(err, ErrFull):
		code = errcode.DiskFull
	case code == "" && errors.Is(err, context.DeadlineExceeded):
		code = errcode.Timeout
	}
	return Result{State: stateOf(code), Code: code, Reason: c.opts.Scrub(err), At: at}
}

// signInCodes are the failures where the place answered and turned the login
// or the key away.
var signInCodes = []string{
	errcode.WrongPassword, errcode.StorageAccess, errcode.SSHAuth, errcode.SSHHostKey,
	errcode.CloudSignIn, errcode.PermissionDenied,
}

func stateOf(code string) State {
	switch {
	case code == errcode.DiskFull:
		return Full
	case slices.Contains(signInCodes, code):
		return AuthFailed
	}
	return Unreachable
}

// Result returns the last result for the location id.
func (c *Checker) Result(id string) (Result, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	r, ok := c.results[id]
	return r.Result, ok
}

// Ran notes that a run on the section domain ended, which makes its
// locations due.
func (c *Checker) Ran(domain string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ran[domain] = c.opts.Now()
}

// Sweep checks every location that is due: never checked, edited since, older
// than Every, or written to by a run since. A busy or switched-off location
// waits.
func (c *Checker) Sweep(ctx context.Context, locs []Location) {
	for _, loc := range locs {
		if ctx.Err() != nil {
			return
		}
		if loc.Scheduled && !loc.Busy && c.due(loc) {
			c.Check(ctx, loc)
		}
	}
}

func (c *Checker) due(loc Location) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	r, ok := c.results[loc.ID]
	if !ok || r.version != loc.Version {
		return true
	}
	at := time.Unix(r.At, 0)
	if c.opts.Now().Sub(at) >= c.opts.Every {
		return true
	}
	return slices.ContainsFunc(loc.Domains, func(d string) bool { return c.ran[d].After(at) })
}

// Soon wakes the schedule for a sweep now rather than at its next poll.
func (c *Checker) Soon() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// Run sweeps the locations list returns every poll and whenever Soon asks,
// until ctx ends.
func (c *Checker) Run(ctx context.Context, poll time.Duration, list func() ([]Location, error)) {
	tick := time.NewTicker(poll)
	defer tick.Stop()
	for {
		if locs, err := list(); err != nil {
			log.Printf("locstate: list the storage locations: %v", err)
		} else {
			c.Sweep(ctx, locs)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-c.wake:
		}
	}
}
