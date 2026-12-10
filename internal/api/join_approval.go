package api

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/junkerderprovinz/bombvault/internal/group"
)

// A member approves another so that the phrase alone lets nobody in. Two
// moments say who the instance joining is without anybody clicking. Home
// shows its words after a fresh sign-in in the window that adds one instance,
// and lets in the first that turns up. The instance joining was handed the
// words by its owner just now, and lets in the one member that expects it.
const (
	expectJoinFor = 10 * time.Minute
	trustJoinFor  = 10 * time.Minute
	letInEvery    = 2 * time.Second
)

// letInSettle is how long the instance joining goes on asking after the
// first member that expects it let it in. An approval reaches every member
// at once, so home's own round lands within it even when another member
// approved first, and two members that expect it leave both waiting.
var letInSettle = 8 * time.Second

// expectJoinIfAsked expects an instance to join when r showed the words for
// a server or a computer to add, as the window on the Instances tab asks.
func (s *Service) expectJoinIfAsked(r *http.Request) {
	var body struct {
		For string `json:"for"`
	}
	if json.NewDecoder(io.LimitReader(r.Body, 1<<10)).Decode(&body) == nil && (body.For == "server" || body.For == "computer") {
		s.expectJoin()
	}
}

// expectJoin lets in the first instance that waits for approval and did not
// wait when the words were shown, and says it expects one until the window
// adopts it or closes.
func (s *Service) expectJoin() {
	before := map[string]bool{}
	for _, w := range s.pairing().Waiting() {
		if !w.There {
			before[w.ID] = true
		}
	}
	turn := s.expectTurn.Add(1)
	s.expectUntil.Store(time.Now().Add(expectJoinFor).UnixNano())
	go s.letInExpected(turn, before)
}

// expectingJoin reports whether a window shows this instance's words to add
// one instance.
func (s *Service) expectingJoin() bool {
	return time.Now().UnixNano() < s.expectUntil.Load()
}

// stopExpecting ends the wait expectJoin began.
func (s *Service) stopExpecting() {
	s.expectTurn.Add(1)
	s.expectUntil.Store(0)
}

func (s *Service) letInExpected(turn uint64, before map[string]bool) {
	tick := time.NewTicker(letInEvery)
	defer tick.Stop()
	stop := s.StopContext()
	for s.expectTurn.Load() == turn && s.expectingJoin() {
		for _, w := range s.pairing().Waiting() {
			if w.There || w.Kind != "" || before[w.ID] {
				continue
			}
			if err := s.pairing().Approve(w.ID); err != nil {
				log.Printf("group: let in %s: %v", w.ID, err)
				break
			}
			log.Printf("group: let in %s, which joined while the words were shown to add an instance", w.ID)
			return
		}
		select {
		case <-stop.Done():
			return
		case <-tick.C:
		}
	}
}

// trustJoined lets in the member that expects this instance after it joined
// with the words its owner typed, once the members had time to answer.
func (s *Service) trustJoined() {
	go s.letInJoined(s.joinTurn.Add(1))
}

func (s *Service) letInJoined(turn uint64) {
	deadline := time.Now().Add(trustJoinFor)
	tick := time.NewTicker(letInEvery)
	defer tick.Stop()
	stop := s.StopContext()
	seen := map[string]group.Hello{}
	var settled time.Time
	for time.Now().Before(deadline) {
		ctx, cancel := context.WithTimeout(stop, letInEvery)
		for id, h := range s.pairing().ExpectedBy(ctx) {
			seen[id] = h
		}
		cancel()
		if settled.IsZero() && len(seen) > 0 {
			settled = time.Now().Add(letInSettle)
		}
		if !settled.IsZero() && !time.Now().Before(settled) {
			break
		}
		select {
		case <-stop.Done():
			return
		case <-tick.C:
		}
		if s.joinTurn.Load() != turn {
			return
		}
	}
	if len(seen) > 1 {
		log.Printf("group: %d members expect this instance, so it waits for its owner to let one in", len(seen))
		return
	}
	for id, h := range seen {
		if err := s.pairing().Approve(id); err != nil {
			log.Printf("group: let in %s: %v", id, err)
			return
		}
		s.joinedThrough.Store(&h.InstanceID)
		log.Printf("group: let in %s, which expected this instance as it joined", id)
	}
}
