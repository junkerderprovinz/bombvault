package api

import (
	"context"
	"errors"
	"maps"
	"strings"

	"github.com/junkerderprovinz/bombvault/internal/remotes"
	"github.com/junkerderprovinz/bombvault/internal/restic"
)

const (
	codeSignedOut    = "signed-out"
	codeOtherAccount = "other-account"
)

var (
	errOtherAccount = errors.New("the backups of this place do not open with this login, so the old one was kept")
	errOtherKind    = errors.New("this place is not kept with that service")
)

// signedOutMarkers are the words of rclone and the services for a sign-in that
// ended or is refused, next to a plain 401. rclone names "config reconnect"
// once a service turned a refresh token down.
var signedOutMarkers = []string{
	"config reconnect", "trust token expired", "incorrect username or password",
	"expired user session", "log in required", "log in failed", "not logged in", "login failed",
	"unauthenticated", "not authenticated", "notauthenticated", "not_authorized",
	"invalidauthenticationtoken", "invalid_access_token", "expired_access_token",
	"invalid access token", "invalid refresh token", "login_token_expired", "incorrect login credentials",
	"authentication failed", "failed to authenticate", "unable to authenticate",
	"attempted logon is invalid", "account password has expired",
	"invalidaccesskeyid", "signaturedoesnotmatch", "expiredtoken",
}

// isSignedOut reports whether a storage answered and refused the sign-in. One
// that cannot be reached says nothing about the sign-in.
func isSignedOut(err error) bool {
	if err == nil || isUnreachable(err) {
		return false
	}
	msg := strings.ToLower(err.Error())
	return !strings.Contains(msg, "timeout") && (isAuthRefusal(msg) || containsAny(msg, signedOutMarkers))
}

// signInLeftovers are what rclone keeps of a sign-in besides rcloneSignInKeys.
// With them a service would be asked with the old session again.
var signInLeftovers = []string{
	"refresh_token", "authorization", "authorization_expiry", "token_expiry",
	"auth_token", "web_token", "captcha_token", "mnemonic", "_auth_session",
}

// renewal is a place that is signed into again. kept are the stored options of
// its remote without those of the old sign-in.
type renewal struct {
	id, repo, remote, dir string
	stored, kept          map[string]string
}

// renewalOf looks up the place repoID names, which has to be one of provider p.
func (s *Service) renewalOf(repoID string, p remotes.Provider) (*renewal, error) {
	repo, _, err := s.androidRepoAndMode(repoID)
	if err != nil {
		return nil, err
	}
	if !isRcloneLocation(repo) {
		return nil, errOtherKind
	}
	remote, dir, _ := strings.Cut(strings.TrimPrefix(repo, "rclone:"), ":")
	conf, err := s.currentRcloneConf()
	if err != nil {
		return nil, err
	}
	stored, ok := remoteOptions(conf, remote)
	if !ok || remoteType(conf, remote) != p.Backend {
		return nil, errOtherKind
	}
	kept := maps.Clone(stored)
	for _, keys := range [][]string{rcloneSignInKeys, signInLeftovers} {
		for _, key := range keys {
			delete(kept, key)
		}
	}
	return &renewal{id: repoID, repo: repo, remote: remote, dir: dir, stored: stored, kept: kept}, nil
}

// renew puts the login of d into the remote of a place once the backups there
// open with it.
func (s *Service) renew(ctx context.Context, again *renewal, d remotes.Draft) error {
	options, err := s.remotes().Settings(ctx, d)
	if err != nil {
		return err
	}
	_, mode, err := s.androidRepoAndMode(again.id)
	if err != nil {
		return err
	}
	return s.replaceRemote(again.remote, d.Backend, again.stored, options, func(check string) error {
		return s.opensAgain(ctx, again.repo, "rclone:"+check+":"+again.dir, mode)
	})
}

// opensAgain checks that loc, where a new login reaches the place kept at was,
// still holds the place's backups. A place without any yet only has to answer.
func (s *Service) opensAgain(ctx context.Context, was, loc string, mode restic.Mode) error {
	_, initialized, err := s.probeOffsiteRepo(ctx, loc, mode)
	if _, other := errors.AsType[*otherEncryptionErr](err); other {
		return nil
	}
	if errors.Is(err, errRepoWrongKey) {
		return errOtherAccount
	}
	if err != nil || initialized {
		return err
	}
	if s.recordedEstablishment(was) != repoNeverEstablished {
		return errOtherAccount
	}
	return nil
}
