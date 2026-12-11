package api

import (
	"cmp"
	"context"

	"github.com/junkerderprovinz/bombvault/internal/restic"
	"github.com/junkerderprovinz/bombvault/internal/restickey"
)

// RescueRepo is a repository an emergency opened, as the rescue stick reads
// disk images out of it.
type RescueRepo struct {
	Name     string
	Location string
	Mode     restic.Mode
}

// ReadEmergencyKit starts an emergency from the text of a recovery kit, with
// the age identity that opens a sealed one.
func (s *Service) ReadEmergencyKit(ctx context.Context, kit, identity string) error {
	return s.ReadEmergency(ctx, emergencyRead{Kit: kit, Identity: identity})
}

// EmergencyRepos lists the repositories the emergency in progress could
// read, with what opens them read only, and the name of the install whose
// backups they hold.
func (s *Service) EmergencyRepos() ([]RescueRepo, string, error) {
	sess, err := s.currentEmergency()
	if err != nil {
		return nil, "", err
	}
	s.emergencyMu.Lock()
	defer s.emergencyMu.Unlock()
	var repos []RescueRepo
	for _, p := range sess.places {
		if p.State != placeReadable {
			continue
		}
		loc := p.Location
		if !restic.IsRemoteRepo(loc) {
			if loc, err = s.resolveRepo(p.Folder); err != nil {
				continue
			}
		}
		repos = append(repos, RescueRepo{
			Name:     cmp.Or(p.Name, p.Domain, p.Kind),
			Location: loc,
			Mode: restic.Mode{
				Encrypted: sess.encrypted, Password: restickey.Derive(sess.backupKey),
				Env: cloudEnv(sess.credsFor(loc)), NoLock: true, NoAmbientCreds: !sess.signInsStored || !isRcloneLocation(loc),
			},
		})
	}
	return repos, sess.origin.Server, nil
}
