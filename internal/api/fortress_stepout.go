package api

import (
	"errors"
	"net/http"

	"github.com/junkerderprovinz/parleyport/kit/fortress"
	kitgroup "github.com/junkerderprovinz/parleyport/kit/group"

	"github.com/junkerderprovinz/bombvault/internal/group"
)

// StepOutOfFortress takes BombVault out of its fortress until it rejoins.
// The other members stop listing it but keep its place, and the pairing
// with BombVault's own instances and phones goes on.
func (s *Service) StepOutOfFortress() error {
	s.house.door.Lock()
	defer s.house.door.Unlock()
	return s.stepOut()
}

// stepOut is StepOutOfFortress with door held.
func (s *Service) stepOut() error {
	if s.fortressNow() == nil {
		return errNoFortress
	}
	err := s.shutFortress(func(f *fortress.Fortress) error {
		if err := f.StepOut(); err != nil {
			return errors.Join(err, f.Close())
		}
		return nil
	})
	return errors.Join(err, s.openFortress())
}

// RejoinFortress takes BombVault back into the fortress it stepped out of,
// on the phrase it holds.
func (s *Service) RejoinFortress() error {
	s.house.door.Lock()
	defer s.house.door.Unlock()
	cfg, ok, err := s.fortressMembership()
	if err != nil {
		return err
	}
	if !ok {
		return errNoFortress
	}
	if s.fortressNow() != nil {
		return errInFortress
	}
	if err := fortress.Rejoin(cfg.Store); err != nil {
		return err
	}
	s.closeFortress()
	return s.openFortress()
}

// stayOut keeps BombVault out of the fortress cfg describes, with door held.
// A pairing that moved into the fortress goes on alone meanwhile.
func (s *Service) stayOut(cfg fortress.Config) error {
	var alone *kitgroup.Group
	var direct http.Handler
	if cfg.Pairing != nil {
		var err error
		if alone, err = fortress.OpenPairing(cfg); err != nil {
			return err
		}
		direct = kitgroup.Direct(alone, s.pairing().Own())
		s.pairing().Follow(alone, group.Domain.GroupKey(cfg.Secret))
	}
	s.house.mu.Lock()
	s.house.out, s.house.alone, s.house.aloneDirect = true, alone, direct
	s.house.mu.Unlock()
	return nil
}

// steppedOut reports whether BombVault stepped out of its fortress.
func (s *Service) steppedOut() bool {
	s.house.mu.Lock()
	defer s.house.mu.Unlock()
	return s.house.out
}

// directWhileOut answers the direct calls of the pairing while BombVault
// stepped out of the fortress, and is nil otherwise.
func (s *Service) directWhileOut() http.Handler {
	s.house.mu.Lock()
	out, direct := s.house.out, s.house.aloneDirect
	s.house.mu.Unlock()
	switch {
	case !out:
		return nil
	case direct != nil:
		return direct
	default:
		return http.HandlerFunc(s.pairing().ServeDirect)
	}
}
