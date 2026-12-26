package boot_test

import (
	"testing"

	"github.com/junkerderprovinz/bombvault/internal/lockbox"
)

func (s *server) startPhone(t *testing.T) *running {
	t.Helper()
	box, err := lockbox.Open(s.dir, lockbox.Options{EnvKey: s.envKey, EnvOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	return s.startWith(t, box)
}

func TestAPhoneSealsItsDataFolderWithoutAPassword(t *testing.T) {
	inTempDir(t)
	s := newServer(t, "config", serverKey, "")
	r := s.startPhone(t)
	r.fill(t)
	r.stop(t)
	if found := given(t, s.dir, secretName, secretRclone, serverKey); len(found) > 0 {
		t.Errorf("the data folder gives away: %v", found)
	}
	again := s.startPhone(t)
	again.holds(t)
	again.stop(t)
}

func TestAPhoneSealsWhatAnOlderVersionLeftOpen(t *testing.T) {
	inTempDir(t)
	s := oldInstall(t, "config", serverKey)
	old := s.start(t)
	old.fill(t)
	old.stop(t)
	if len(given(t, s.dir, secretName)) == 0 {
		t.Fatal("the old database is sealed already")
	}
	r := s.startPhone(t)
	r.holds(t)
	r.stop(t)
	if found := given(t, s.dir, secretName, secretRclone, serverKey); len(found) > 0 {
		t.Errorf("the data folder gives away: %v", found)
	}
}
