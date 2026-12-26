package api

import (
	"context"
	"fmt"
	"log"
	"slices"
	"sync"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/backup"
	"github.com/junkerderprovinz/bombvault/internal/model"
	"github.com/junkerderprovinz/bombvault/internal/store"
)

// containerGroup is what one step of a container run backs up: a stack that
// goes down as a whole, or a single container with an empty project.
type containerGroup struct {
	project string
	names   []string
}

// BackupContainers backs up the containers one after another and calls done
// with the outcome of each. While stacks are kept together, the running
// containers of a compose stack stop together, are read one after another and
// start again in dependency order.
func (s *Service) BackupContainers(ctx context.Context, names []string, done func(name string, err error)) {
	for _, g := range s.containerGroups(ctx, names) {
		if g.project == "" {
			done(g.names[0], s.backupOneForBatch(ctx, g.names[0]))
			continue
		}
		s.backupStackTogether(ctx, g, done)
	}
}

// containerGroups collects the containers of each stack at the place of its
// first one. A stack counts from two running containers on, BombVault's own
// aside, since a single one is stopped and started for its backup anyway.
func (s *Service) containerGroups(ctx context.Context, names []string) []containerGroup {
	stackOf := s.stacksKeptTogether(ctx)
	var groups []containerGroup
	at := map[string]int{}
	for _, name := range names {
		project := stackOf[name]
		if i, ok := at[project]; ok && project != "" {
			groups[i].names = append(groups[i].names, name)
			continue
		}
		at[project] = len(groups)
		groups = append(groups, containerGroup{project: project, names: []string{name}})
	}
	return groups
}

// stacksKeptTogether maps each container to the stack it is backed up with.
func (s *Service) stacksKeptTogether(ctx context.Context) map[string]string {
	settings, err := s.store.GetSettings()
	if err != nil || !settings.StacksTogether {
		return nil
	}
	infos, err := s.docker.List(ctx)
	if err != nil {
		log.Printf("api: listing the stacks to back up together: %v", err)
		return nil
	}
	self := s.selfContainerName(ctx)
	running := map[string]int{}
	for _, c := range infos {
		if c.State == "running" && c.Name != self && !passingContainer(c) {
			running[c.Stack]++
		}
	}
	out := map[string]string{}
	for _, c := range infos {
		if c.Stack != "" && c.Name != self && !passingContainer(c) && running[c.Stack] > 1 {
			out[c.Name] = c.Stack
		}
	}
	return out
}

// stackRun backs up the members of one stack. Every member is an ordinary
// backup in a goroutine of its own, and only one of them moves at a time: a
// round gives each the turn until it reaches the next point they all wait at.
type stackRun struct {
	svc      *Service
	ctx      context.Context
	project  string
	settings store.Settings
	members  []*stackSeat

	// wait is why the whole stack waits, once a member was deferred.
	wait    *backup.DeferredError
	stopErr map[string]error
	stopped []backup.StopContainer
	since   time.Time
	up      backup.StackUp
}

// stackSeat is the place of one container in the run of its stack.
type stackSeat struct {
	run  *stackRun
	name string
	turn chan struct{}
	back chan struct{}
	done bool
	err  error
	also []backup.StopContainer
}

type stackSeatKey struct{}

// stackSeatOf is the place of the backup under ctx in the run of its stack,
// or nil for a backup of its own.
func stackSeatOf(ctx context.Context) *stackSeat {
	m, _ := ctx.Value(stackSeatKey{}).(*stackSeat)
	return m
}

func (s *Service) backupStackTogether(ctx context.Context, g containerGroup, done func(name string, err error)) {
	settings, err := s.store.GetSettings()
	if err != nil {
		for _, name := range g.names {
			done(name, fmt.Errorf("read settings: %w", err))
		}
		return
	}
	defer s.lockDomain("containers")()
	r := &stackRun{svc: s, ctx: context.WithoutCancel(ctx), project: g.project, settings: settings, stopErr: map[string]error{}}
	for _, name := range g.names {
		m := &stackSeat{run: r, name: name, turn: make(chan struct{}), back: make(chan struct{})}
		r.members = append(r.members, m)
		go func() {
			<-m.turn
			m.err = s.backupOneForBatch(context.WithValue(ctx, stackSeatKey{}, m), m.name)
			m.done = true
			m.back <- struct{}{}
		}()
	}

	r.round(done)
	r.round(done)
	if !r.left() {
		return
	}
	func() {
		defer r.start()
		r.stop()
		r.round(done)
	}()
	r.round(done)
}

// round gives every member that is still at it the turn once.
func (r *stackRun) round(done func(name string, err error)) {
	for _, m := range r.members {
		if m.done {
			continue
		}
		m.turn <- struct{}{}
		<-m.back
		if !m.done {
			continue
		}
		// Stopping the others would take the database away from an app that is
		// busy, so the whole stack waits for it.
		if reason, deferred := backup.IsDeferred(m.err); deferred && r.wait == nil {
			r.wait = &backup.DeferredError{Reason: m.name + ": " + reason, Leader: m.name}
		}
		done(m.name, m.err)
	}
}

func (r *stackRun) left() bool {
	return slices.ContainsFunc(r.members, func(m *stackSeat) bool { return !m.done })
}

// stop takes the stack down, dependents first, along with the containers its
// members stop for their own backup.
func (r *stackRun) stop() {
	s := r.svc
	down, cutOff, err := r.goingDown()
	if err != nil {
		for _, m := range r.members {
			r.stopErr[m.name] = err
		}
		return
	}
	r.up.CutOff = cutOff
	names := make([]string, len(down))
	for i, c := range down {
		names[i] = c.Name
	}
	if err := (containerRestarts{st: s.store}).Mark(names); err != nil {
		log.Printf("api: recording the containers of %q about to stop failed: %v", r.project, err) //nolint:gosec // G706: %q-quoted
	}
	log.Printf("api: stopping the stack %q for its backup: %q", r.project, names) //nolint:gosec // G706: %q-quoted
	r.since = time.Now()
	var mu sync.Mutex
	for _, level := range backup.StopLevels(down) {
		var wg sync.WaitGroup
		for _, i := range level {
			wg.Go(func() {
				c := down[i]
				isDown, err := s.stopHeld(r.ctx, c)
				mu.Lock()
				defer mu.Unlock()
				if isDown {
					r.stopped = append(r.stopped, c)
				}
				if err == nil {
					return
				}
				log.Printf("api: stopping %q with the stack %q failed: %v", c.Name, r.project, err) //nolint:gosec // G706: %q-quoted
				r.stopErr[c.Name] = err
				if c.Sharer {
					r.up.CutOff = append(r.up.CutOff, c.Name)
				}
			})
		}
		wg.Wait()
	}
	if err := (containerRestarts{st: s.store}).Clear(slices.DeleteFunc(names, func(name string) bool {
		return slices.ContainsFunc(r.stopped, func(c backup.StopContainer) bool { return c.Name == name })
	})); err != nil {
		log.Printf("api: clearing the record of the containers of %q that kept running: %v", r.project, err) //nolint:gosec // G706: %q-quoted
	}
}

// goingDown lists the running containers of the stack and those its members
// stop with them. BombVault itself comes back in cutOff when it shares the
// network of one of them.
func (r *stackRun) goingDown() (down []backup.StopContainer, cutOff []string, err error) {
	s := r.svc
	infos, err := s.docker.List(r.ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("list the containers of the stack %q: %w", r.project, err)
	}
	var names []string
	add := func(name string) {
		if name != s.selfContainerName(r.ctx) && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	for _, c := range infos {
		if c.Stack == r.project && c.State == "running" && !passingContainer(c) {
			add(c.Name)
		}
	}
	for _, m := range r.members {
		if m.done {
			continue
		}
		for _, c := range m.also {
			add(c.Name)
		}
	}
	found := map[string]model.Inspect{}
	for _, name := range names {
		in, err := s.inspectNamed(r.ctx, name)
		if err != nil {
			return nil, nil, fmt.Errorf("inspect %q of the stack %q: %w", name, r.project, err)
		}
		if in.HostConfig.AutoRemove {
			log.Printf("api: %q of the stack %q keeps running, Docker would delete it once stopped", name, r.project) //nolint:gosec // G706: %q-quoted
			continue
		}
		if in.Running {
			found[name] = in
		}
	}
	for _, name := range names {
		if in, ok := found[name]; ok {
			down = append(down, backup.StopContainer{Name: name, ID: in.ID, WasRunning: true, Joins: neededBy(name, found)})
		}
	}
	down, cutOff = s.withSharers(r.ctx, "", model.Inspect{}, down)
	return down, cutOff, nil
}

// neededBy names the containers in all that name comes up after: those it
// depends on, and a database it says nothing about unless that one depends on
// it.
func neededBy(name string, all map[string]model.Inspect) []string {
	var needs []string
	for other, in := range all {
		if other == name {
			continue
		}
		if dependsOnContainer(all[name], other, in) || (startsBefore(all[name], other, in) && !reaches(other, name, all, map[string]bool{})) {
			needs = append(needs, other)
		}
	}
	slices.Sort(needs)
	return needs
}

// reaches reports whether from depends on to, directly or through others.
func reaches(from, to string, all map[string]model.Inspect, seen map[string]bool) bool {
	if from == to {
		return true
	}
	seen[from] = true
	for next, in := range all {
		if !seen[next] && dependsOnContainer(all[from], next, in) && reaches(next, to, all, seen) {
			return true
		}
	}
	return false
}

// start brings the stack back up in dependency order.
func (r *stackRun) start() {
	if len(r.stopped) == 0 {
		return
	}
	s := r.svc
	r.up.NotBack = backup.RestartInOrder(r.ctx, s.docker, r.stopped, r.settings.RestartHealthWait,
		time.Duration(r.settings.RestartHealthTimeoutSec)*time.Second)
	r.up.Window = time.Since(r.since)
	names := make([]string, len(r.stopped))
	for i, c := range r.stopped {
		names[i] = c.Name
		if h, err := s.docker.Health(r.ctx, c.ID); err == nil && !h.Running && !slices.Contains(r.up.NotBack, c.Name) {
			r.up.NotBack = append(r.up.NotBack, c.Name)
		}
	}
	if err := (containerRestarts{st: s.store}).Clear(names); err != nil {
		log.Printf("api: clearing the record of the restarted stack %q failed: %v", r.project, err) //nolint:gosec // G706: %q-quoted
	}
	log.Printf("api: the stack %q is up again after %s", r.project, r.up.Window.Round(time.Second)) //nolint:gosec // G706: %q-quoted
}

// meet hands the turn back until every member has come this far.
func (m *stackSeat) meet() {
	m.back <- struct{}{}
	<-m.turn
}

// Ready implements backup.Stack.
func (m *stackSeat) Ready() *backup.DeferredError {
	m.meet()
	return m.run.wait
}

// Down implements backup.Stack.
func (m *stackSeat) Down(also []backup.StopContainer) error {
	m.also = also
	m.meet()
	return m.run.stopErr[m.name]
}

// Up implements backup.Stack. A container that is no member of the run is
// reported by the first member to ask, so the notice about it goes out once.
func (m *stackSeat) Up() backup.StackUp {
	m.meet()
	r := m.run
	mine := backup.StackUp{CutOff: r.up.CutOff, Window: r.up.Window}
	r.up.CutOff = nil
	r.up.NotBack = slices.DeleteFunc(r.up.NotBack, func(name string) bool {
		isMember := slices.ContainsFunc(r.members, func(o *stackSeat) bool { return o != m && !o.done && o.name == name })
		if !isMember {
			mine.NotBack = append(mine.NotBack, name)
		}
		return !isMember
	})
	return mine
}

// backupsSharingTime is by how much the time limit of a backup under ctx grows.
// The clock of a stack's member also runs while the others are read.
func backupsSharingTime(ctx context.Context) time.Duration {
	if m := stackSeatOf(ctx); m != nil {
		return time.Duration(len(m.run.members))
	}
	return 1
}

var _ backup.Stack = (*stackSeat)(nil)
