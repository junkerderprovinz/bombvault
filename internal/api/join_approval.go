package api

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"time"
)

// A member approves another so that the phrase alone lets nobody in. Two
// moments say who the instance joining is without anybody clicking. Home
// shows its words after a fresh sign-in in the window that adds one instance,
// and lets in the first that turns up. The instance joining was handed the
// words by its owner just now, and lets in the first member that let it in.
const (
	homeLetsInFor   = 30 * time.Minute
	joinerLetsInFor = 10 * time.Minute
	letInEvery      = 2 * time.Second
)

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
// wait when the words were shown.
func (s *Service) expectJoin() {
	before := map[string]bool{}
	for _, w := range s.pairing().Waiting() {
		if !w.There {
			before[w.ID] = true
		}
	}
	go s.letInFirst(homeLetsInFor, "joined while the words were shown to add an instance", func(context.Context) []string {
		var out []string
		for _, w := range s.pairing().Waiting() {
			if !w.There && w.Kind == "" && !before[w.ID] {
				out = append(out, w.ID)
			}
		}
		return out
	})
}

// trustJoined lets in the first member that let this instance in after it
// joined with the words its owner typed.
func (s *Service) trustJoined() {
	go s.letInFirst(joinerLetsInFor, "let this instance in as it joined", s.pairing().LetInBy)
}

// letInFirst approves the first member pick names within the time it has,
// unless this instance set out to let in another one since.
func (s *Service) letInFirst(within time.Duration, why string, pick func(context.Context) []string) {
	turn := s.joinTurn.Add(1)
	deadline := time.Now().Add(within)
	tick := time.NewTicker(letInEvery)
	defer tick.Stop()
	stop := s.StopContext()
	for s.joinTurn.Load() == turn && time.Now().Before(deadline) {
		ctx, cancel := context.WithTimeout(stop, letInEvery)
		ids := pick(ctx)
		cancel()
		if len(ids) > 0 {
			if err := s.pairing().Approve(ids[0]); err != nil {
				log.Printf("group: let in %s: %v", ids[0], err)
			} else {
				log.Printf("group: let in %s, which %s", ids[0], why)
				return
			}
		}
		select {
		case <-stop.Done():
			return
		case <-tick.C:
		}
	}
}
