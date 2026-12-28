package api

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/store"
)

// errGiveUpDuringUpkeep keeps a shared repository in place while restic
// forgets or prunes there.
var errGiveUpDuringUpkeep = errors.New("BombVault is tidying up the shared repository right now. Give it up once that is done")

const (
	// giveUpQuiet bounds how long the members hold back their copies while
	// this server gives its shared repository up.
	giveUpQuiet = 10 * time.Minute
	// sharedServerStop bounds the stop of the shared repository's server.
	sharedServerStop = 10 * time.Second
)

// GiveUpSharedRepo ends the shared repository this server holds: its server
// goes, and so do the copy targets here that point at it. The repository stays
// in its folder. It returns the names of the servers that did not hear of it,
// which are told once the group reaches them again.
func (s *Service) GiveUpSharedRepo(ctx context.Context) (untold []string, err error) {
	if !s.sharedUpkeep.take() {
		return nil, errGiveUpDuringUpkeep
	}
	defer s.sharedUpkeep.done()
	ss, ok, err := s.store.GetSharedRepoServer()
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errNoSharedRepo
	}
	sr, _, err := s.store.SharedRepoAt(ss.Repo)
	if err != nil {
		return nil, err
	}
	lift, err := s.holdSharedCopies(ctx, sr)
	if err != nil {
		return nil, err
	}
	defer lift()
	if err := s.dropSharedRepo(ctx, ss, sr); err != nil {
		return nil, err
	}
	return s.tellGivenUp(ctx), nil
}

// holdSharedCopies keeps this server and the members from starting a copy to
// sr until lift is called, and refuses while one of them is still copying. A
// member that does not answer holds nothing up.
func (s *Service) holdSharedCopies(ctx context.Context, sr store.SharedRepo) (lift func(), err error) {
	g, err := s.store.GetGroupState()
	if err != nil {
		return nil, err
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		return nil, err
	}
	until := time.Now().Add(giveUpQuiet)
	var copying []string
	if s.sharedCopies.hush(g.InstanceID, []string{sr.Repo}, until) {
		copying = append(copying, instanceDisplayName(settings))
	}
	var others []store.SharedMember
	if s.ownsSharedRepo(sr) {
		others = slices.DeleteFunc(slices.Clone(sr.Members), func(m store.SharedMember) bool { return m.Instance == g.InstanceID })
	}
	members := s.groupMembers()
	quiet, busy := askQuiet(ctx, others, members, until)
	lift = func() {
		s.sharedCopies.lift(g.InstanceID)
		for _, m := range quiet {
			members.release(ctx, m)
		}
	}
	for _, m := range busy {
		copying = append(copying, m.Name)
	}
	if len(copying) > 0 {
		lift()
		return nil, fmt.Errorf("still copying into the shared repository: %s. Give it up once that is done", strings.Join(copying, ", "))
	}
	return lift, nil
}

func (s *Service) dropSharedRepo(ctx context.Context, ss store.SharedRepoServer, sr store.SharedRepo) error {
	s.sharedMu.Lock()
	defer s.sharedMu.Unlock()
	joins, err := s.store.ListSharedJoins(store.SharedJoinIn)
	if err != nil {
		return err
	}
	live, err := s.docker.InspectName(ctx, ss.ContainerName)
	if err != nil {
		return err
	}
	if live != "" {
		if err := s.docker.Stop(ctx, ss.ContainerName, sharedServerStop); err != nil {
			return err
		}
		if err := s.docker.Remove(ctx, ss.ContainerName); err != nil {
			return err
		}
	}
	// The logins lie beside the repository, where a server set up in the same
	// folder would read them again.
	logins := []string{ss.User}
	for _, j := range joins {
		if j.User != "" {
			logins = append(logins, j.User)
		}
	}
	for _, user := range logins {
		if err := s.writeHtpasswd(ss.Folder, user, ""); err != nil {
			log.Printf("shared repository: take back the login %q: %v", user, err) //nolint:gosec // G706: a login name this server made up
		}
	}
	here := func(t store.OffsiteTarget) bool { return sameRepoLocation(t.Repo, ss.Repo) }
	return s.store.GiveUpSharedRepo(sr.ID, here, s.toldOfGivingUp(sr, joins), clearOffsiteFields)
}

// toldOfGivingUp lists the servers that have to hear that this server gives sr
// up: the ones that asked to join and the members. A repository another server
// took over goes on without this one, so nobody has to.
func (s *Service) toldOfGivingUp(sr store.SharedRepo, joins []store.SharedJoin) []store.SharedJoin {
	if !s.ownsSharedRepo(sr) {
		return nil
	}
	var out []store.SharedJoin
	for _, j := range joins {
		if j.State == store.SharedJoinAsked || j.State == store.SharedJoinAllowed || j.State == store.SharedJoinJoined {
			out = append(out, store.SharedJoin{
				Direction: store.SharedJoinIn, MemberID: j.MemberID, MemberName: j.MemberName, Host: j.Host,
				State: store.SharedJoinRemoved, CreatedAt: j.CreatedAt, DecidedAt: j.DecidedAt,
			})
		}
	}
	// The members of a repository this server took over joined the holder
	// before it, so they have no join here.
	for _, m := range sr.Members {
		if m.Instance == sr.Owner || slices.ContainsFunc(out, func(j store.SharedJoin) bool { return j.MemberID == m.Instance }) {
			continue
		}
		out = append(out, store.SharedJoin{
			Direction: store.SharedJoinIn, MemberID: m.Instance, MemberName: m.Name, Host: m.Host,
			State: store.SharedJoinRemoved, DecidedAt: time.Now().Unix(),
		})
	}
	return out
}

// tellGivenUp tells every server still to hear of it that the shared
// repository it asked for or copied into is given up, and returns the names of
// those it did not reach.
func (s *Service) tellGivenUp(ctx context.Context) []string {
	joins, err := s.store.ListSharedJoins(store.SharedJoinIn)
	if err != nil {
		log.Printf("shared repository: %v", err)
		return nil
	}
	var untold []string
	for _, j := range joins {
		if j.State == store.SharedJoinRemoved && !s.tellOneGivenUp(ctx, j.MemberID) {
			untold = append(untold, j.MemberName)
		}
	}
	return untold
}

func (s *Service) tellOneGivenUp(ctx context.Context, memberID string) bool {
	s.sharedMu.Lock()
	defer s.sharedMu.Unlock()
	// The server may have asked to join a new shared repository meanwhile.
	j, ok, err := s.store.GetSharedJoin(store.SharedJoinIn, memberID)
	if err != nil {
		log.Printf("shared repository: %v", err)
		return false
	}
	if !ok || j.State != store.SharedJoinRemoved {
		return true
	}
	// A server nobody answered yet never was a member.
	state := store.SharedJoinRemoved
	if j.DecidedAt == 0 {
		state = store.SharedJoinRefused
	}
	if !s.tellSharedAnswer(ctx, memberID, state) {
		return false
	}
	if err := s.store.DeleteSharedJoin(store.SharedJoinIn, memberID); err != nil {
		log.Printf("shared repository: %v", err)
	}
	return true
}

// handleGiveUpSharedRepo ends the shared repository this instance holds and
// names the servers that have still to hear of it.
// DELETE /api/shared-repo
func (h *Handler) handleGiveUpSharedRepo(w http.ResponseWriter, r *http.Request) {
	if !h.requireSignIn(w, r, "giving up the shared repository") {
		return
	}
	// Stopping the server takes a moment, and a page closed meanwhile must not
	// leave it half done.
	untold, err := h.svc.GiveUpSharedRepo(context.WithoutCancel(r.Context()))
	if err != nil {
		writeJSON(w, http.StatusOK, failEnvelope(err))
		return
	}
	h.replanAfterTargetChange()
	if untold == nil {
		untold = []string{}
	}
	writeJSON(w, http.StatusOK, okEnvelope(map[string]any{"untold": untold}))
}
