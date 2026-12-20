package api

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// receiverLoginWait covers the 30 seconds rest-server takes at most to read a
// login it was just given. A variable so a test does not wait it out.
var receiverLoginWait = 35 * time.Second

// receiverAddress is a location in a user's folder on a rest-server. under is
// what follows that folder, as it is written and with its leading slash.
type receiverAddress struct {
	host, user, under string
}

// parseReceiverAddress takes apart a location that carries its login and
// starts with the folder of that user.
func parseReceiverAddress(loc string) (receiverAddress, bool) {
	addr, ok := strings.CutPrefix(strings.TrimSpace(loc), "rest:")
	if !ok {
		return receiverAddress{}, false
	}
	u, err := url.Parse(addr)
	if err != nil || u.User == nil || u.User.Username() == "" {
		return receiverAddress{}, false
	}
	_, path, _ := strings.Cut(strings.TrimPrefix(addr, u.Scheme+"://"), "/")
	folder, under, _ := strings.Cut(strings.TrimRight(path, "/"), "/")
	if name, err := url.PathUnescape(folder); err != nil || name != u.User.Username() {
		return receiverAddress{}, false
	}
	if under != "" {
		under = "/" + under
	}
	return receiverAddress{host: u.Host, user: u.User.Username(), under: under}, true
}

// renewReceiverLogin puts login, the address of the phone's folder on a
// receiver, into the place repoID and into every other one the phone has on
// that server, each once the backups there open with it.
func (s *Service) renewReceiverLogin(ctx context.Context, repoID, login string) error {
	place, err := s.store.GetNamedRepo(repoID)
	if err != nil {
		return err
	}
	was, ok := parseReceiverAddress(place.Repo)
	fresh, valid := parseReceiverAddress(login)
	if !ok || !valid || fresh.under != "" {
		return errOtherKind
	}
	login = strings.TrimRight(strings.TrimSpace(login), "/")
	if err := s.awaitReceiverLogin(ctx, login); err != nil {
		return err
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		return err
	}
	rows, err := s.store.ListNamedRepos()
	if err != nil {
		return err
	}
	moves := map[string]string{}
	for _, row := range rows {
		at, ok := parseReceiverAddress(row.Repo)
		if !ok || at.host != was.host || at.user != was.user {
			continue
		}
		loc := login + at.under
		err := s.opensAgain(ctx, row.Repo, loc, s.primaryModeFor(settings, "files", loc))
		if errors.Is(err, errOtherAccount) && row.ID != repoID {
			log.Printf("receiver: the backups of %q are not there with the new login, so it keeps the old one", row.Name)
			continue
		}
		if err != nil {
			return err
		}
		moves[row.ID] = loc
	}
	return s.store.MoveNamedRepos(moves)
}

// awaitReceiverLogin waits until the receiver takes a login it handed out a
// moment ago.
func (s *Service) awaitReceiverLogin(ctx context.Context, login string) error {
	deadline := time.Now().Add(receiverLoginWait)
	for {
		err := s.receiverLoginHolds(ctx, login)
		if !isSignedOut(err) || time.Now().After(deadline) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(receiverRetry):
		}
	}
}

// receiverLoginHolds asks the rest-server of loc whether it takes the login in
// it. Whether a repository is there makes no difference.
func (s *Service) receiverLoginHolds(ctx context.Context, loc string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	addr := strings.TrimRight(strings.TrimPrefix(strings.TrimSpace(loc), "rest:"), "/") + "/config"
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, addr, nil) //nolint:gosec // G704: the address is a place of this phone
	if err != nil {
		return err
	}
	res, err := s.restHTTPClient().Do(req) //nolint:gosec // G704: the address is a place of this phone
	if err != nil {
		return err
	}
	_ = res.Body.Close()
	if res.StatusCode == http.StatusUnauthorized {
		return fmt.Errorf("the server answered %s", res.Status)
	}
	return nil
}
